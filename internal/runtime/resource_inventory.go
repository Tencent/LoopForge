package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"github.com/dustin/go-humanize"
)

var resourceRunID = regexp.MustCompile(`^run-[a-zA-Z0-9_-]{1,60}$`)

func ValidResourceRunID(id string) bool { return resourceRunID.MatchString(id) }

// Only a Runner's bound runs/<owner> tree or the local manager's own root
// qualifies. Never take a path or Docker name from an HTTP request.
type ResourceRoots struct {
	Roots      []string
	RunnerBase func(string) string
}

func (roots ResourceRoots) directory(root, id string) bool {
	if !resourceRunID.MatchString(id) || !filepath.IsAbs(root) {
		return false
	}
	if roots.RunnerBase != nil && filepath.Join(roots.RunnerBase(id), "runs") != root {
		return false
	}
	for _, p := range []string{root, filepath.Join(root, id)} {
		info, err := os.Lstat(p)
		if err != nil && !os.IsNotExist(err) || err == nil && !info.IsDir() {
			return false
		}
	}
	return true
}

func (roots ResourceRoots) owner(name, source string) string {
	for _, root := range roots.Roots {
		rel, err := filepath.Rel(root, source)
		id, sub, _ := strings.Cut(filepath.ToSlash(rel), "/")
		if err != nil || !roots.directory(root, id) {
			continue
		}
		if roots.RunnerBase != nil {
			if sub == "workspace" && strings.HasPrefix(name, "agentflow-rt-") {
				// Only a direct checkout qualifies. Never follow a symlink to
				// a different run, even if a container is named like ours.
				if info, err := os.Lstat(filepath.Join(root, id, sub)); err != nil && !os.IsNotExist(err) || err == nil && !info.IsDir() {
					continue
				}
				return id
			}
		} else if sub == "" && (name == "agentflow-"+id || name == "agentflow-"+id+"-browser" || name == "agentflow-"+id+"-scripts") {
			return id
		}
	}
	return ""
}

type dockerResource struct {
	ID, Name, State, Source string
	Created                 time.Time
	SizeRw                  *int64
}

// Docker inspect is restricted to metadata fields. In particular, do not read
// Config.Env. Batch inspection avoids a docker process per container.
const resourceFormat = `{"ID":{{json .Id}},"Name":{{json .Name}},"State":{{json .State.Status}},"Created":{{json .Created}},"Source":{{range .Mounts}}{{if and (eq .Destination "/workspace") (eq .Type "bind")}}{{json .Source}}{{end}}{{end}}`

func (roots ResourceRoots) containers(ctx context.Context, sizes bool) (map[string][]domain.ContainerUsage, error) {
	groups := map[string][]domain.ContainerUsage{}
	ids, err := exec.CommandContext(ctx, "docker", "ps", "-aq", "--no-trunc", "--filter", "name=^/agentflow-").Output()
	if err != nil {
		return groups, err
	}
	var failure error
	for chunk := range slices.Chunk(strings.Fields(string(ids)), 100) {
		format := resourceFormat
		args := []string{"inspect", "--type", "container"}
		if sizes {
			args = append(args, "--size")
			format += `,"SizeRw":{{json .SizeRw}}`
		}
		args = append(args, "-f", format+"}")
		lines, err := exec.CommandContext(ctx, "docker", append(args, chunk...)...).Output()
		if err != nil {
			failure = err
		}
		for line := range bytes.Lines(lines) {
			var m dockerResource
			if json.Unmarshal(line, &m) != nil || m.ID == "" {
				continue
			}
			name := strings.TrimPrefix(m.Name, "/")
			if id := roots.owner(name, m.Source); id != "" {
				groups[id] = append(groups[id], domain.ContainerUsage{ID: m.ID, Name: name, State: m.State, Created: m.Created, Writable: m.SizeRw})
			}
		}
	}
	return groups, failure
}

func sampleContainers(ctx context.Context, groups map[string][]domain.ContainerUsage) bool {
	live := map[string]*domain.ContainerUsage{}
	var ids []string
	for _, group := range groups {
		for i, c := range group {
			if c.State == "running" {
				live[c.ID] = &group[i]
				ids = append(ids, c.ID)
			}
		}
	}
	for chunk := range slices.Chunk(ids, 100) {
		args := []string{"stats", "--no-stream", "--no-trunc", "--format", "{{.ID}} {{.CPUPerc}} {{.MemUsage}}"}
		out, _ := exec.CommandContext(ctx, "docker", append(args, chunk...)...).Output()
		for line := range bytes.Lines(out) {
			f := strings.Fields(string(line))
			if len(f) < 3 {
				continue
			}
			c := live[f[0]]
			if c == nil {
				continue
			}
			cpu, e := strconv.ParseFloat(strings.TrimSuffix(f[1], "%"), 64)
			mem, err := humanize.ParseBytes(f[2])
			if e == nil && err == nil {
				c.CPU = &cpu
				c.Memory = &mem
				delete(live, c.ID)
			}
		}
	}
	return len(live) == 0
}

func (roots ResourceRoots) Inventory(ctx context.Context, sizes bool) domain.MachineUsage {
	m := domain.MachineUsage{At: time.Now().UTC(), Cores: runtime.NumCPU()}
	before, busy := cpuTicks()
	groups, err := roots.containers(ctx, sizes)
	m.Partial = !sampleContainers(ctx, groups) || err != nil
	dirs := map[string]string{}
	for _, root := range roots.Roots {
		entries, err := os.ReadDir(root)
		if err != nil && !os.IsNotExist(err) {
			m.Partial = true
		}
		for _, entry := range entries {
			id := entry.Name()
			if entry.IsDir() && roots.directory(root, id) {
				dirs[id] = filepath.Join(root, id)
				if groups[id] == nil {
					groups[id] = []domain.ContainerUsage{}
				}
			}
		}
	}
	// Keep expensive directory scans off the normal refresh path.
	for id, group := range groups {
		path := dirs[id]
		w := domain.WorkspaceUsage{RunID: id, Containers: group, Exists: path != ""}
		if sizes && w.Exists {
			var n int64
			err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if d.Type().IsRegular() {
					info, e := d.Info()
					if e != nil {
						return e
					}
					n += info.Size()
				}
				return nil
			})
			if err == nil {
				w.Bytes = &n
			} else {
				m.Partial = true
			}
		}
		m.Workspaces = append(m.Workspaces, w)
	}
	slices.SortFunc(m.Workspaces, func(a, b domain.WorkspaceUsage) int { return strings.Compare(a.RunID, b.RunID) })
	if len(roots.Roots) > 0 {
		hostUsage(ctx, &m, roots.Roots[0])
	}
	if total, used := cpuTicks(); total > before && used >= busy {
		v := 100 * float64(used-busy) / float64(total-before)
		m.CPU = &v
	}
	return m
}

func cpuTicks() (uint64, uint64) {
	data, _ := os.ReadFile("/proc/stat")
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 {
		return 0, 0
	}
	var total, busy uint64
	for i, field := range fields[1:9] {
		v, _ := strconv.ParseUint(field, 10, 64)
		total += v
		if i != 3 && i != 4 {
			busy += v
		}
	}
	return total, busy
}

func hostUsage(ctx context.Context, m *domain.MachineUsage, path string) {
	if b, _ := os.ReadFile("/proc/loadavg"); len(strings.Fields(string(b))) >= 3 {
		m.Load = strings.Join(strings.Fields(string(b))[:3], " ")
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			var key string
			var n uint64
			fmt.Sscan(s.Text(), &key, &n)
			switch key {
			case "MemTotal:":
				m.Memory = n * 1024
			case "MemAvailable:":
				m.Available = n * 1024
			}
		}
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		path = filepath.Dir(path)
	}
	if filepath.IsAbs(path) {
		b, _ := exec.CommandContext(ctx, "df", "-Pk", path).Output()
		_, row, _ := strings.Cut(string(b), "\n")
		fields := strings.Fields(row)
		if len(fields) >= 5 {
			n, _ := strconv.ParseUint(fields[1], 10, 64)
			m.Disk = n * 1024
			n, _ = strconv.ParseUint(fields[3], 10, 64)
			m.Free = n * 1024
		}
	}
}

// A confirmed removal may only target the exact IDs that were inspected.
// Docker names can be reused between the snapshot and sandbox.Close. A
// companion missing from the snapshot must not be removed by guessing its name.
type selectedContainersKey struct{}

func WithSelectedContainers(ctx context.Context, group []domain.ContainerUsage) context.Context {
	selected := make(map[string]string, len(group))
	for _, c := range group {
		selected[c.Name] = c.ID
	}
	return context.WithValue(ctx, selectedContainersKey{}, selected)
}

// Check the entire set under the Runner's exclusive checkout gate. A stale
// selection must never remove a newly created sandbox with a recycled name.
func (roots ResourceRoots) CheckGroup(ctx context.Context, id string, ids []string) ([]domain.ContainerUsage, error) {
	groups, err := roots.containers(ctx, false)
	if err != nil {
		return nil, err
	}
	group := groups[id]
	if len(ids) == 0 || len(group) != len(ids) {
		return nil, fmt.Errorf("sandbox changed")
	}
	for _, c := range group {
		if !slices.Contains(ids, c.ID) {
			return nil, fmt.Errorf("sandbox changed")
		}
	}
	return group, nil
}

func (roots ResourceRoots) RemoveRemaining(ctx context.Context, id string, ids []string) error {
	groups, err := roots.containers(ctx, false)
	if err != nil {
		return err
	}
	for _, c := range groups[id] {
		if !slices.Contains(ids, c.ID) {
			return fmt.Errorf("sandbox changed")
		}
	}
	for _, c := range groups[id] {
		if err := removeDockerContainer(ctx, c.ID); err != nil {
			return err
		}
	}
	return nil
}

// Package platformupdate reads the stable platform release channel.
package platformupdate

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

const releaseAPI = "https://api.github.com/repos/Tencent/LoopForge/releases/latest"
const taggedSource = "https://raw.githubusercontent.com/Tencent/LoopForge/"

//go:embed releases.json
var bundled []byte

type Release struct {
	Tag         string `json:"tag"`
	Date        string `json:"date"`
	Notes       string `json:"notes"`
	NotesEn     string `json:"notesEn"`
	UpgradeFrom string `json:"upgradeFrom,omitempty"` // Oldest release whose Compose upgrade is fully handled by start.sh pull.
}

// Official tags use three SemVer components and an optional YYYYMMDD build date.
func ValidTag(tag string) bool {
	if len(tag) > 100 || !semver.IsValid(tag) || semver.Canonical(tag)+semver.Build(tag) != tag {
		return false
	}
	if date := semver.Build(tag); date != "" {
		_, err := time.Parse("20060102", date[1:])
		return err == nil
	}
	return true
}

func stable(tag string) bool {
	return ValidTag(tag) && semver.Prerelease(tag) == "" && semver.Compare(tag, "v0.3.0") >= 0
}

func ImageTag(tag string) string { return strings.ReplaceAll(strings.TrimPrefix(tag, "v"), "+", "_") }

type Build struct {
	Tag     string `json:"tag,omitempty"`
	Date    string `json:"date,omitempty"`
	Version string `json:"version"`
	Commit  string `json:"commit,omitempty"`
}

func Current(commit string, history []Release) Build {
	tag := strings.TrimSpace(os.Getenv("LOOPFORGE_RELEASE_VERSION"))
	if !ValidTag(tag) {
		tag = ""
	}
	build := Build{Tag: tag, Commit: commit, Version: tag}
	if tag != "" {
		if suffix := semver.Build(tag); suffix != "" {
			date, _ := time.Parse("20060102", suffix[1:])
			build.Date = date.Format(time.DateOnly)
		} else {
			for _, r := range history {
				if r.Tag == tag {
					build.Date = r.Date
					break
				}
			}
		}
	} else {
		build.Version = "dev"
		build.Date = strings.TrimSpace(os.Getenv("LOOPFORGE_BUILD_DATE"))
		if _, err := time.Parse(time.DateOnly, build.Date); err != nil {
			build.Date = ""
		}
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, setting := range info.Settings {
				if setting.Key == "vcs.revision" && build.Commit == "" {
					build.Commit = setting.Value
				}
				if setting.Key == "vcs.time" && build.Date == "" {
					if t, err := time.Parse(time.RFC3339, setting.Value); err == nil {
						build.Date = t.UTC().Format(time.DateOnly)
					}
				}
			}
		}
	}
	if build.Date == "" && tag == "" {
		raw, _ := os.ReadFile("/app/loopforge-build-date")
		if d, err := time.Parse(time.DateOnly, strings.TrimSpace(string(raw))); err == nil {
			build.Date = d.Format(time.DateOnly)
		}
	}
	if build.Date != "" && semver.Build(tag) == "" {
		build.Version += "+" + strings.ReplaceAll(build.Date, "-", "")
	}
	return build
}

func parseHistory(data []byte) ([]Release, error) {
	var history []Release
	if err := json.Unmarshal(data, &history); err != nil || len(history) == 0 {
		return nil, errors.New("empty or invalid platform release history")
	}
	for i, r := range history {
		d, err := time.Parse(time.DateOnly, r.Date)
		suffix := semver.Build(r.Tag)
		if err != nil || !stable(r.Tag) || r.Notes == "" || r.NotesEn == "" ||
			(suffix != "" && suffix != "+"+d.Format("20060102")) ||
			(i > 0 && semver.Compare(history[i-1].Tag, r.Tag) <= 0) ||
			(r.UpgradeFrom != "" && (!stable(r.UpgradeFrom) || semver.Compare(r.UpgradeFrom, r.Tag) >= 0)) {
			return nil, fmt.Errorf("invalid release entry %q", r.Tag)
		}
	}
	return history, nil
}

type Catalog struct {
	mu       sync.Mutex
	checkMu  sync.Mutex
	client   *http.Client
	snapshot Snapshot
	attempt  time.Time
}

func (c *Catalog) Cached() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

type Snapshot struct {
	History          []Release `json:"history"`
	Latest           string    `json:"latest,omitempty"`
	CheckedAt        string    `json:"checkedAt,omitempty"`
	CheckFailed      bool      `json:"checkFailed,omitempty"`
	NotesUnavailable bool      `json:"notesUnavailable,omitempty"`
}

func NewCatalog() *Catalog {
	history, err := parseHistory(bundled)
	if err != nil {
		panic(err)
	}
	return &Catalog{client: &http.Client{Timeout: 8 * time.Second}, snapshot: Snapshot{History: history}}
}

func (c *Catalog) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release feed HTTP %d", resp.StatusCode)
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if len(data) > limit {
		return nil, errors.New("release feed too large")
	}
	return data, err
}

// Check coalesces requests across browsers and retains known history while offline.
func (c *Catalog) Check(force bool) Snapshot {
	c.checkMu.Lock()
	defer c.checkMu.Unlock()
	snapshot := c.Cached()
	ttl := 6 * time.Hour
	if snapshot.CheckFailed || snapshot.NotesUnavailable {
		ttl = 5 * time.Minute
	}
	if force {
		ttl = 5 * time.Second
	}
	if time.Since(c.attempt) < ttl {
		return snapshot
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	c.attempt = time.Now()
	snapshot.CheckFailed = true
	defer func() {
		c.mu.Lock()
		c.snapshot = snapshot
		c.mu.Unlock()
	}()
	data, err := c.get(ctx, releaseAPI)
	var release struct {
		Tag        string    `json:"tag_name"`
		Published  time.Time `json:"published_at"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
	}
	if err != nil || json.Unmarshal(data, &release) != nil || release.Draft || release.Prerelease || !stable(release.Tag) {
		return snapshot
	}
	if semver.Compare(release.Tag, snapshot.History[0].Tag) > 0 || (snapshot.NotesUnavailable && release.Tag == snapshot.History[0].Tag) {
		data, err = c.get(ctx, taggedSource+release.Tag+"/internal/platformupdate/releases.json")
		history, parseErr := parseHistory(data)
		snapshot.NotesUnavailable = err != nil || parseErr != nil || history[0].Tag != release.Tag
		if !snapshot.NotesUnavailable {
			snapshot.History = history
		} else if release.Tag != snapshot.History[0].Tag {
			// GitHub confirmed the release, but its upgrade compatibility is
			// unknown. Keep the notification and offer its manual instructions.
			// The tag's build date stands in for a missing published_at.
			date := ""
			if !release.Published.IsZero() {
				date = release.Published.UTC().Format(time.DateOnly)
			} else if build := semver.Build(release.Tag); build != "" {
				if d, err := time.Parse("20060102", build[1:]); err == nil {
					date = d.Format(time.DateOnly)
				}
			}
			row := Release{Tag: release.Tag, Date: date,
				Notes: "请查看此版本的完整发布说明。", NotesEn: "See the full release notes for this version."}
			snapshot.History = append([]Release{row}, snapshot.History...)
		}
	}
	snapshot.Latest = release.Tag
	snapshot.CheckFailed = false
	snapshot.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	return snapshot
}

func (s Snapshot) Update(current string) (Release, bool) {
	if s.CheckFailed || !ValidTag(current) || s.Latest == "" || semver.Compare(s.Latest, current) <= 0 {
		return Release{}, false
	}
	for _, r := range s.History {
		if r.Tag == s.Latest {
			return r, true
		}
	}
	return Release{}, false
}

func (r Release) CanUpgradeFrom(tag string) bool {
	return stable(tag) && r.UpgradeFrom != "" && semver.Compare(tag, r.UpgradeFrom) >= 0 && semver.Compare(tag, r.Tag) < 0
}

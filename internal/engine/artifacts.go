package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/runtime"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

const maxArtifactBytes = 1 << 20

// artifactSeq keeps IDs unique when parallel branches publish in the same
// clock tick.
var artifactSeq atomic.Uint64

func materializeInputs(workspace string, wf domain.WorkflowDefinition, node domain.WorkflowNode, run domain.Run, open ...func(string) (io.ReadCloser, error)) (string, error) {
	sources, selected, stale := selectArtifactInputs(wf, node, run)
	if err := runtime.RemoveArtifactInputs(workspace, stale); err != nil {
		return "", err
	}
	var manifest strings.Builder
	for _, artifact := range selected {
		if artifact.Name == "repository-patch" {
			if !sources[artifact.NodeID] {
				continue
			}
			repoWorkspace := repositoryWorkspacePath(workspace, domain.RepositoryContext{WorkspaceDir: artifact.RepositoryDir})
			summary := repositoryPatchSummary(artifact)
			if workspaceHasRepoWork(workspace, repoWorkspace) {
				fmt.Fprintf(&manifest, "## %s / repository-patch (%s)\n\nSkipped applying; this run already owns the workspace. Read the files with git status / git diff.\n\n%s\n\n", artifact.NodeID, artifact.RepositoryDir, summary)
				continue
			}
			if body := repositoryPatchApplyBody(artifact); looksLikeGitDiff(body) {
				if err := applyRepositoryPatch(repoWorkspace, body); err != nil {
					return "", fmt.Errorf("apply repository-patch from %s (%s): %w", artifact.NodeID, artifact.RepositoryDir, err)
				}
				fmt.Fprintf(&manifest, "## %s / repository-patch (%s)\n\nApplied a legacy unified diff (sha %s).\n\n%s\n\n", artifact.NodeID, artifact.RepositoryDir, artifact.SHA256, summary)
				continue
			}
			fmt.Fprintf(&manifest, "## %s / repository-patch (%s)\n\nNo full diff is stored. The run workspace is the source of truth.\n\n%s\n\n", artifact.NodeID, artifact.RepositoryDir, summary)
			continue
		}
		rel := artifactInputRelPath(run, artifact)
		if err := materializeOneInput(workspace, rel, artifact, open); err != nil {
			return "", fmt.Errorf("写入交接输入 %s：%w", rel, err)
		}
		writeInputManifestEntry(&manifest, artifact, rel)
	}
	handoffManifest, err := materializeSOPHandoffInputs(workspace, run)
	if err != nil {
		return "", err
	}
	manifest.WriteString(handoffManifest)
	return strings.TrimSpace(manifest.String()), nil
}

func materializeOneInput(workspace, rel string, artifact domain.Artifact, open []func(string) (io.ReadCloser, error)) error {
	if len(open) == 0 {
		return runtime.WriteArtifactInput(workspace, rel, "", strings.NewReader(artifact.Content))
	}
	body, err := open[0](artifact.ID)
	if err != nil {
		return err
	}
	defer body.Close()
	return runtime.WriteArtifactInput(workspace, rel, artifact.SHA256, body)
}

// Patches and legacy handoff transcripts are inspected as text. All ordinary
// deliverables can be opened directly by the workspace that consumes them.
func (e *Engine) loadHandoffText(run *domain.Run, wf domain.WorkflowDefinition, nodeID string) {
	direct := make(map[string]bool)
	for _, edge := range wf.Edges {
		if edge.Target == nodeID {
			direct[edge.Source] = true
		}
	}
	for i, artifact := range run.Artifacts {
		handoff := run.WorkflowSnapshot.GroupSOPHandoff != nil && artifact.NodeID == groupSOPHandoffNode
		if !handoff && !(artifact.Name == "repository-patch" && direct[artifact.NodeID]) {
			continue
		}
		if stored, ok := e.repo.Artifact(run.ID, artifact.ID); ok {
			run.Artifacts[i].Content = stored.Content
		}
	}
}

// artifactInputRelPath is where an upstream artifact is mounted for the
// consuming node, relative to the run workspace.
func artifactInputRelPath(run domain.Run, artifact domain.Artifact) string {
	segments := []string{".agentflow", "inputs", safePathSegment(nodeControlKey(run, artifact.NodeID))}
	if artifact.RepositoryDir != "" {
		segments = append(segments, safePathSegment(artifact.RepositoryDir))
	}
	segments = append(segments, safePathSegment(artifact.Name)+extensionFor(artifact.MediaType))
	return strings.Join(segments, "/")
}

func writeInputManifestEntry(manifest *strings.Builder, artifact domain.Artifact, rel string) {
	fmt.Fprintf(manifest, "## %s / %s\n\n- path: `%s`\n- sha256: `%s`\n- bytes: %d\n\nRead this file; the body is not inlined in the prompt.\n\n", artifact.NodeID, artifact.Name, rel, artifact.SHA256, max(artifact.Size, int64(len(artifact.Content))))
}

// recoverMisplacedArtifacts copies required deliverables into the sandbox when
// the worker wrote them to the host checkout (localPath) or a nested path.
func recoverMisplacedArtifacts(workspace, hostLocalPath string, node domain.WorkflowNode) []string {
	// Repository-scoped outputs intentionally live below each repository root.
	// Treating those paths as misplaced would copy the first matching artifact
	// into the Run root and collapse distinct outputs from multiple repositories.
	if normalizeExecutionScope(node.ExecutionScope) == domain.ExecutionScopeRepositories {
		return nil
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil
	}
	defer root.Close()
	var recovered []string
	for _, contract := range node.ArtifactOutputs {
		clean := filepath.Clean(contract.Path)
		if clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			continue
		}
		rel := filepath.ToSlash(clean)
		if !fs.ValidPath(rel) {
			continue
		}
		dest := filepath.Join(workspace, clean)
		if _, err := root.Lstat(rel); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		base := filepath.Base(clean)
		type recoverySource struct{ base, path string }
		candidates := []recoverySource{{workspace, findNamedFile(workspace, base, 4)}}
		if host := strings.TrimSpace(hostLocalPath); host != "" {
			candidates = append(candidates,
				recoverySource{host, filepath.Join(host, clean)},
				recoverySource{host, filepath.Join(host, base)},
				recoverySource{host, findNamedFile(host, base, 2)},
			)
		}
		for _, candidate := range candidates {
			src := candidate.path
			if src == "" || candidate.base == "" || src == dest {
				continue
			}
			data, ok := readRegularSource(candidate.base, src, domain.MaxSOPArtifactBytes)
			if !ok {
				continue
			}
			if err := writeRecoveredArtifact(root, rel, data); err != nil {
				continue
			}
			recovered = append(recovered, contract.Path+" ← "+src)
			removeUntrackedHostLeak(hostLocalPath, src)
			break
		}
	}
	return recovered
}

// readRegularSource reads candidate beneath base only when every path
// component is a real directory/file, never a symbolic link. This prevents a
// host checkout directory symlink from exposing files outside the checkout.
func readRegularSource(base, candidate string, limit int64) ([]byte, bool) {
	base, candidate = strings.TrimSpace(base), strings.TrimSpace(candidate)
	if base == "" || candidate == "" {
		return nil, false
	}
	rel, err := filepath.Rel(base, candidate)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, false
	}
	rel = filepath.ToSlash(rel)
	if !fs.ValidPath(rel) {
		return nil, false
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, false
	}
	defer root.Close()
	parts := strings.Split(rel, "/")
	prefix := ""
	for i, part := range parts {
		if prefix == "" {
			prefix = part
		} else {
			prefix += "/" + part
		}
		info, err := root.Lstat(prefix)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil, false
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return nil, false
			}
		} else if !info.Mode().IsRegular() || info.Size() > limit {
			return nil, false
		}
	}
	file, err := root.Open(rel)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, false
	}
	return data, true
}

// writeRecoveredArtifact writes rel beneath the workspace root without
// following a symlink out of it. os.Root rejects path escapes through links,
// and O_EXCL refuses a file that appeared after the Lstat check.
func writeRecoveredArtifact(root *os.Root, rel string, data []byte) error {
	if dir := path.Dir(rel); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	file, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func findNamedFile(root, name string, maxDepth int) string {
	if strings.TrimSpace(root) == "" || name == "" {
		return ""
	}
	var found string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || found != "" {
			return err
		}
		if d.IsDir() {
			base := d.Name()
			if base == ".git" || base == "node_modules" || base == ".agentflow" {
				if path != root {
					return filepath.SkipDir
				}
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr == nil && rel != "." && strings.Count(rel, string(os.PathSeparator))+1 >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == name {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func removeUntrackedHostLeak(host, path string) {
	host = strings.TrimSpace(host)
	if host == "" || path == "" {
		return
	}
	rel, err := filepath.Rel(host, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return
	}
	cmd := exec.Command("git", "-C", host, "ls-files", "--error-unmatch", rel)
	if cmd.Run() != nil {
		_ = os.Remove(path)
	}
}

func (e *Engine) freezeAvailableArtifacts(runID string, node domain.WorkflowNode, attempt, generation int, workspace string, outputs nodeOutputs, output string) []domain.Artifact {
	current, ok := e.repo.RunProgress(runID)
	if !ok || !shouldCommitNodeOutcome(current, current.Nodes[node.ID], generation, attempt, false) {
		return nil
	}
	recovered := recoverNodeOutputs(outputs, workspace, current.Repository.LocalPath, node)
	if len(recovered) > 0 {
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "artifact", Name: "artifact.recovered", Phase: "progress", Message: "失败路径收回交付物：" + strings.Join(recovered, "；")})
	}
	artifacts, err := collectArtifactsMode(outputs, current, node, output, true)
	if err != nil || len(artifacts) == 0 {
		return nil
	}
	saved := false
	updated := e.updateRunAt(runID, false, func(r *domain.Run) {
		if !shouldCommitNodeOutcome(*r, r.Nodes[node.ID], generation, attempt, false) {
			return
		}
		r.Artifacts = append(r.Artifacts, artifacts...)
		saved = true
	})
	if !updated || !saved {
		return nil
	}
	for _, artifact := range artifacts {
		e.observe(runID, node.ID, domain.TelemetryEvent{Category: "artifact", Name: "artifact.published", Phase: "finish", Message: artifact.Name, Attributes: map[string]any{"artifactId": artifact.ID, "path": artifact.Path, "mediaType": artifact.MediaType, "size": artifact.Size, "sha256": artifact.SHA256}})
	}
	return artifacts
}

// validateArtifactContracts is deliberately run before verification gates.
// Gates may inspect declared files, but they must never be used to manufacture
// a missing deliverable that the Agent was required to produce.
func validateArtifactContracts(workspace string, run domain.Run, node domain.WorkflowNode) error {
	return validateArtifactOutputs(workspaceOutputs(workspace), run, node)
}

func validateArtifactOutputs(outputs nodeOutputs, run domain.Run, node domain.WorkflowNode) error {
	contracts := node.ArtifactOutputs
	contractTargets := []domain.RepositoryContext{{}}
	if normalizeExecutionScope(node.ExecutionScope) == domain.ExecutionScopeRepositories {
		contractTargets = run.RepositoryContexts()
		if len(contractTargets) == 0 && len(contracts) > 0 {
			return errors.New("逐仓库产物需要 Run 至少绑定一个代码仓库")
		}
	}
	for _, rc := range contractTargets {
		for _, contract := range contracts {
			rel, ok := artifactRelPath(rc.WorkspaceDir, contract.Path)
			if contract.Name == "" || !ok {
				return fmt.Errorf("invalid artifact %q path %q", contract.Name, contract.Path)
			}
			if !contract.Required {
				continue
			}
			if err := checkArtifactOutput(outputs, rel); err != nil {
				return fmt.Errorf("%s (%s): %w", contract.Name, rel, err)
			}
		}
	}
	return nil
}

func collectArtifacts(workspace string, run domain.Run, node domain.WorkflowNode, output string) ([]domain.Artifact, error) {
	return collectArtifactsMode(workspaceOutputs(workspace), run, node, output, false)
}

func collectArtifactsBestEffort(workspace string, run domain.Run, node domain.WorkflowNode, output string) ([]domain.Artifact, error) {
	return collectArtifactsMode(workspaceOutputs(workspace), run, node, output, true)
}

func collectArtifactsMode(outputs nodeOutputs, run domain.Run, node domain.WorkflowNode, output string, bestEffort bool, warnings ...func(string)) ([]domain.Artifact, error) {
	warn := func(message string) {
		if len(warnings) != 0 {
			warnings[0](message)
		}
	}
	attempt := 0
	if nr := run.Nodes[node.ID]; nr != nil {
		attempt = nr.Attempt
	}
	contracts := node.ArtifactOutputs
	out := make([]domain.Artifact, 0, len(contracts)+2)
	if len(contracts) == 0 && !bestEffort {
		out = append(out, newArtifact(run.ID, node.ID, attempt, "result", "result.md", "text/markdown", boundArtifactPayload([]byte(output))))
	}
	contractTargets := []domain.RepositoryContext{{}}
	if normalizeExecutionScope(node.ExecutionScope) == domain.ExecutionScopeRepositories {
		contractTargets = run.RepositoryContexts()
		if len(contractTargets) == 0 && len(contracts) > 0 && !bestEffort {
			return nil, errors.New("逐仓库产物需要 Run 至少绑定一个代码仓库")
		}
	}
	for _, rc := range contractTargets {
		for _, contract := range contracts {
			rel, ok := artifactRelPath(rc.WorkspaceDir, contract.Path)
			if contract.Name == "" || !ok {
				if bestEffort {
					continue
				}
				return nil, fmt.Errorf("invalid artifact %q path %q", contract.Name, contract.Path)
			}
			mediaType := contract.MediaType
			if mediaType == "" {
				mediaType = inferArtifactMediaType(contract.Path)
			}
			artifact := newArtifact(run.ID, node.ID, attempt, contract.Name, filepath.Clean(contract.Path), mediaType, nil)
			content, blob, err := collectOutputFile(outputs, rel, artifact.ID)
			if err != nil {
				if bestEffort || !contract.Required {
					if !bestEffort && !errors.Is(err, fs.ErrNotExist) {
						warn(fmt.Sprintf("跳过可选产物 %s（%s）：%s", contract.Name, rel, err))
					}
					continue
				}
				return nil, fmt.Errorf("%s (%s): %w", contract.Name, rel, err)
			}
			if blob.ID != "" {
				artifact.BlobID, artifact.Size, artifact.SHA256 = blob.ID, blob.Size, blob.SHA256
			} else {
				setArtifactBody(&artifact, content)
			}
			artifact.RepositoryDir = rc.WorkspaceDir
			out = append(out, artifact)
		}
	}
	patchTargets := run.RepositoryContexts()
	if len(patchTargets) == 0 {
		// Runs without any repository context still collect a workspace-root
		// patch so handoff between nodes keeps working.
		patchTargets = []domain.RepositoryContext{{}}
	}
	for _, rc := range patchTargets {
		patch, err := outputs.repositoryPatch(rc)
		if err != nil {
			warn(fmt.Sprintf("跳过仓库变更清单 %s：%s", rc.WorkspaceDir, err))
			continue
		}
		if len(patch) == 0 {
			continue
		}
		if len(patch) > domain.MaxSOPArtifactBytes {
			warn(fmt.Sprintf("跳过超大仓库变更清单 %s（%d 字节，超过 %d 字节上限）", rc.WorkspaceDir, len(patch), domain.MaxSOPArtifactBytes))
			continue
		}
		name := "repository.patch"
		if rc.WorkspaceDir != "" {
			name = fmt.Sprintf("repository-%s.patch", rc.WorkspaceDir)
		}
		artifact := newArtifact(run.ID, node.ID, attempt, "repository-patch", name, "text/plain", patch)
		artifact.RepositoryDir = rc.WorkspaceDir
		out = append(out, artifact)
	}
	if len(out) == 0 {
		if bestEffort {
			return nil, nil
		}
		out = append(out, newArtifact(run.ID, node.ID, attempt, "result", "result.md", "text/markdown", boundArtifactPayload([]byte(output))))
	}
	return out, nil
}

func boundArtifactPayload(body []byte) []byte {
	if len(body) <= domain.MaxSOPArtifactBytes {
		return body
	}
	const notice = "\n\n... [truncated: exceeded 20 MiB artifact limit]\n"
	limit := domain.MaxSOPArtifactBytes - len(notice)
	if limit < 0 {
		limit = 0
	}
	return append(append([]byte(nil), body[:limit]...), notice...)
}

func reportedArtifactBlob(outputs nodeOutputs, rel string) (domain.ArtifactBlob, bool) {
	if reported, ok := outputs.(*reportedOutputs); ok {
		return reported.artifactBlob(rel)
	}
	return domain.ArtifactBlob{}, false
}

func requiredNodeArtifacts(wf domain.WorkflowDefinition, node domain.WorkflowNode, artifacts []domain.Artifact) []domain.Artifact {
	// A collected routing artifact is evidence for the decision we commit.
	// Even an optional contract must be retained once used for routing.
	required := routingArtifactNames(wf, node.ID)
	for _, contract := range node.ArtifactOutputs {
		if contract.Required {
			required[contract.Name] = true
		}
	}
	var out []domain.Artifact
	for _, artifact := range artifacts {
		if required[artifact.Name] {
			out = append(out, artifact)
		}
	}
	return out
}

func latestInputArtifacts(artifacts []domain.Artifact, direct, prior map[string]bool) []domain.Artifact {
	// Dedup by (node, repository, name, path): multi-repository runs emit one
	// repository-patch artifact per repository sharing the same logical name
	// but distinct paths; all of them must survive.
	type key struct{ node, repository, name, path string }
	best := map[key]domain.Artifact{}
	for _, artifact := range artifacts {
		if !includeArtifact(direct, prior, artifact) {
			continue
		}
		k := key{artifact.NodeID, artifact.RepositoryDir, artifact.Name, artifact.Path}
		prev, ok := best[k]
		if !ok || artifact.Attempt > prev.Attempt || artifact.Attempt == prev.Attempt && artifact.CreatedAt.After(prev.CreatedAt) {
			best[k] = artifact
		}
	}
	out := make([]domain.Artifact, 0, len(best))
	for _, artifact := range best {
		out = append(out, artifact)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NodeID != out[j].NodeID {
			return out[i].NodeID < out[j].NodeID
		}
		if out[i].RepositoryDir != out[j].RepositoryDir {
			return out[i].RepositoryDir < out[j].RepositoryDir
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Historical outputs remain auditable. Only the current successful attempt can
// supply artifacts to downstream nodes.
func currentNodeArtifacts(run domain.Run) []domain.Artifact {
	var active []domain.Artifact
	for _, artifact := range run.Artifacts {
		if node := run.Nodes[artifact.NodeID]; node != nil && node.Status != "succeeded" {
			continue
		}
		if !run.ArtifactIsStale(artifact) {
			active = append(active, artifact)
		}
	}
	return active
}

func selectArtifactInputs(wf domain.WorkflowDefinition, node domain.WorkflowNode, run domain.Run) (map[string]bool, []domain.Artifact, []string) {
	direct := map[string]bool{}
	for _, edge := range wf.Edges {
		if edge.Target == node.ID {
			direct[edge.Source] = true
		}
	}
	prior := ancestors(wf, node.ID)
	// Sibling patches must not be reapplied to the shared checkout.
	for id := range routedReworkInputs(wf, run, node.ID) {
		prior[id] = true
	}
	selected := latestInputArtifacts(currentNodeArtifacts(run), direct, prior)
	paths := map[string]bool{}
	for _, artifact := range selected {
		paths[artifactInputRelPath(run, artifact)] = true
	}
	var stale []string
	for _, artifact := range run.Artifacts {
		if artifact.Name == "repository-patch" || !run.ArtifactIsStale(artifact) {
			continue
		}
		// Retire a producer's previous inputs when that producer restarts.
		// Its old aliases can still be in the shared checkout even though
		// the producer is not an ancestor of itself.
		if artifact.NodeID != node.ID && !includeArtifact(direct, prior, artifact) {
			continue
		}
		rel := artifactInputRelPath(run, artifact)
		if !paths[rel] {
			stale = append(stale, rel)
			paths[rel] = true
		}
	}
	sort.Strings(stale)
	return direct, selected, stale
}

func includeArtifact(direct, prior map[string]bool, artifact domain.Artifact) bool {
	if direct[artifact.NodeID] {
		return true
	}
	return prior[artifact.NodeID] && artifact.Name != "repository-patch"
}

func artifactPromptBody(artifact domain.Artifact) string {
	if artifact.Name == "repository-patch" {
		return repositoryPatchSummary(artifact)
	}
	return artifact.Content
}

func newArtifact(runID, nodeID string, attempt int, name, path, mediaType string, content []byte) domain.Artifact {
	now := time.Now().UTC()
	art := domain.Artifact{ID: fmt.Sprintf("artifact-%d-%d", now.UnixNano(), artifactSeq.Add(1)), RunID: runID, NodeID: nodeID, Attempt: attempt, Name: name, Path: path, MediaType: mediaType, CreatedAt: now}
	setArtifactBody(&art, content)
	return art
}

func setArtifactBody(art *domain.Artifact, content []byte) {
	art.Size = int64(len(content))
	art.SHA256 = fmt.Sprintf("%x", sha256.Sum256(content))
	art.Content = string(content)
}

func inferArtifactMediaType(relPath string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(relPath))) {
	case ".html", ".htm":
		return "text/html"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	default:
		return "text/markdown"
	}
}

func appendArtifact(run *domain.Run, nodeID string, attempt int, name, path, mediaType string, content []byte) {
	run.Artifacts = append(run.Artifacts, newArtifact(run.ID, nodeID, attempt, name, path, mediaType, content))
}

package engine

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

var (
	errOutputNotRegular     = errors.New("is not a regular file")
	errOutputTooLarge       = fmt.Errorf("超过产物大小上限 %d MiB", domain.MaxSOPArtifactBytes>>20)
	errLegacyOutputTooLarge = fmt.Errorf("超过旧版执行机器的 %d MiB 单文件回传限制，请将执行机器升级到 %s", domain.MaxInlineRunnerArtifactBytes>>20, domain.RunnerVersionArtifactTransfer)
	errArtifactTransfer     = errors.New("产物交接失败")
)

// nodeOutputs is where the engine reads what a node produced: the
// control-plane sandbox workspace, or what the execution machine reported.
// Paths are workspace-relative and slash-separated.
type nodeOutputs interface {
	readFile(rel string) ([]byte, error)
	repositoryPatch(rc domain.RepositoryContext) ([]byte, error)
}

type workspaceOutputs string

func (w workspaceOutputs) readFile(rel string) ([]byte, error) {
	file, _, err := w.openFile(rel)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readWorkspaceOutput(file)
}

func (w workspaceOutputs) openFile(rel string) (*os.File, int64, error) {
	root, err := os.OpenRoot(string(w))
	if err != nil {
		return nil, 0, err
	}
	defer root.Close()
	info, err := root.Stat(rel)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errOutputNotRegular
	}
	if info.Size() > domain.MaxSOPArtifactBytes {
		return nil, 0, errOutputTooLarge
	}
	file, err := root.Open(rel)
	return file, info.Size(), err
}

func readWorkspaceOutput(file io.Reader) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(file, domain.MaxSOPArtifactBytes+1))
	if len(content) > domain.MaxSOPArtifactBytes {
		return nil, errOutputTooLarge
	}
	return content, err
}

type archivedWorkspaceOutputs struct {
	workspaceOutputs
	baseline runtime.ArtifactOutputBaseline
	save     func(string, io.Reader) (domain.ArtifactBlob, error)
}

func (w archivedWorkspaceOutputs) openFile(rel string) (*os.File, int64, error) {
	file, size, err := w.workspaceOutputs.openFile(rel)
	if err != nil || w.baseline[rel] == nil {
		return file, size, err
	}
	info, err := file.Stat()
	if err == nil && w.baseline.Unchanged(rel, info) {
		err = runtime.ErrStaleArtifactOutput
	}
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	return file, size, nil
}

func (w archivedWorkspaceOutputs) archiveFile(rel, id string) ([]byte, domain.ArtifactBlob, error) {
	file, size, err := w.openFile(rel)
	if err != nil {
		return nil, domain.ArtifactBlob{}, err
	}
	defer file.Close()
	if size <= domain.MaxInlineRunnerArtifactBytes {
		content, err := readWorkspaceOutput(file)
		return content, domain.ArtifactBlob{}, err
	}
	blob, err := w.save(id, file)
	if errors.Is(err, domain.ErrArtifactTooLarge) {
		return nil, blob, errOutputTooLarge
	}
	if err != nil {
		return nil, blob, fmt.Errorf("%w：%w", errArtifactTransfer, err)
	}
	return nil, blob, nil
}

func checkArtifactOutput(outputs nodeOutputs, rel string) error {
	if _, ok := reportedArtifactBlob(outputs, rel); ok {
		return nil
	}
	if local, ok := outputs.(archivedWorkspaceOutputs); ok {
		file, _, err := local.openFile(rel)
		if err != nil {
			return err
		}
		return file.Close()
	}
	_, err := outputs.readFile(rel)
	return err
}

func collectOutputFile(outputs nodeOutputs, rel, id string) ([]byte, domain.ArtifactBlob, error) {
	if local, ok := outputs.(archivedWorkspaceOutputs); ok {
		return local.archiveFile(rel, id)
	}
	// Preserve legacy readers of small inline metadata such as MR information.
	if blob, ok := reportedArtifactBlob(outputs, rel); ok && blob.Size > domain.MaxInlineRunnerArtifactBytes {
		return nil, blob, nil
	}
	content, err := outputs.readFile(rel)
	return content, domain.ArtifactBlob{}, err
}

func recoverNodeOutputs(outputs nodeOutputs, workspace, hostLocalPath string, node domain.WorkflowNode) []string {
	switch out := outputs.(type) {
	case *reportedOutputs:
		return out.takeRecovered()
	case archivedWorkspaceOutputs:
		if len(out.baseline) != 0 {
			// A same-named file elsewhere in the shared workspace has no
			// evidence that it was written for this replay.
			return nil
		}
	}
	return recoverMisplacedArtifacts(workspace, hostLocalPath, node)
}

func (w workspaceOutputs) repositoryPatch(rc domain.RepositoryContext) ([]byte, error) {
	workspace := string(w)
	return collectRepositoryPatch(workspace, repositoryWorkspacePath(workspace, rc), rc)
}

// reportedOutputs holds what the execution machine reported for the current
// invocation of one node. It replaces the control-plane copy of the
// workspace for artifact validation, registration, and the gate result.
type reportedOutputs struct {
	inputs          []domain.RunnerInputFile
	staleInputs     []string
	previousOutputs map[string]map[string]bool
	freshOutputs    map[string]string
	transfer        bool
	openBlob        func(string) (io.ReadCloser, error)

	mu        sync.Mutex
	files     map[string]string
	blobs     map[string]domain.ArtifactBlob
	errors    map[string]string
	tooLarge  map[string]bool
	patches   map[string]string
	recovered []string
}

func newReportedOutputs(inputs []domain.RunnerInputFile) *reportedOutputs {
	r := &reportedOutputs{inputs: inputs, freshOutputs: map[string]string{}}
	r.reset()
	return r
}

// reset forgets the previous invocation; the runner reports the full current
// state of the workspace every time.
func (r *reportedOutputs) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files = map[string]string{}
	r.blobs = map[string]domain.ArtifactBlob{}
	r.errors = map[string]string{}
	r.tooLarge = map[string]bool{}
	r.patches = map[string]string{}
	r.recovered = nil
}

// absorb merges one task report. Script nodes dispatch one task per
// repository target, so reports of the same invocation accumulate.
func (r *reportedOutputs) absorb(outputs *domain.RunnerTaskOutputs) {
	if outputs == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	fresh := make(map[string]bool, len(outputs.FreshOutputFiles))
	for _, rel := range outputs.FreshOutputFiles {
		fresh[rel] = true
	}
	for rel, content := range outputs.Files {
		r.clearFile(rel)
		if r.outputIsStale(rel, runtime.WorkspaceContentSHA(content), fresh[rel]) {
			r.errors[rel] = runtime.ErrStaleArtifactOutput.Error()
		} else {
			r.files[rel] = content
		}
	}
	for rel, blob := range outputs.FileBlobs {
		r.clearFile(rel)
		if r.outputIsStale(rel, blob.SHA256, fresh[rel]) {
			r.errors[rel] = runtime.ErrStaleArtifactOutput.Error()
		} else {
			r.blobs[rel] = blob
		}
	}
	for rel, message := range outputs.FileErrors {
		r.clearFile(rel)
		r.errors[rel] = message
	}
	for _, rel := range outputs.TooLarge {
		r.clearFile(rel)
		r.tooLarge[rel] = true
	}
	for dir, patch := range outputs.Patches {
		r.patches[dir] = patch
	}
	r.recovered = append(r.recovered, outputs.Recovered...)
}

// Older runners do not report file identity. An unchanged digest from a
// previous attempt is insufficient evidence that they produced a new output.
func (r *reportedOutputs) outputIsStale(rel, digest string, fresh bool) bool {
	if fresh {
		r.freshOutputs[rel] = digest
		return false
	}
	return r.previousOutputs[rel][digest] && r.freshOutputs[rel] != digest
}

func (r *reportedOutputs) requireFreshOutputs(inv *domain.RunnerInvocation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rel := range inv.OutputFiles {
		if _, tracked := r.previousOutputs[rel]; !tracked {
			continue
		}
		inv.FreshOutputFiles = append(inv.FreshOutputFiles, rel)
		if digest := r.freshOutputs[rel]; digest != "" {
			if inv.RetainedOutputSHA256 == nil {
				inv.RetainedOutputSHA256 = map[string]string{}
			}
			inv.RetainedOutputSHA256[rel] = digest
		}
	}
}

func (r *reportedOutputs) clearFile(rel string) {
	delete(r.files, rel)
	delete(r.blobs, rel)
	delete(r.errors, rel)
	delete(r.tooLarge, rel)
}

func (r *reportedOutputs) artifactBlob(rel string) (domain.ArtifactBlob, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	blob, ok := r.blobs[rel]
	return blob, ok
}

func (r *reportedOutputs) takeRecovered() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.recovered
	r.recovered = nil
	return out
}

func (r *reportedOutputs) readFile(rel string) ([]byte, error) {
	r.mu.Lock()
	tooLarge, message := r.tooLarge[rel], r.errors[rel]
	content, inline := r.files[rel]
	blob, staged := r.blobs[rel]
	r.mu.Unlock()
	switch {
	case tooLarge && !r.transfer:
		return nil, errLegacyOutputTooLarge
	case tooLarge:
		return nil, errOutputTooLarge
	case message != "":
		return nil, fmt.Errorf("%w：%s", errArtifactTransfer, message)
	case inline:
		return []byte(content), nil
	case staged && r.openBlob != nil:
		body, err := r.openBlob(blob.ID)
		if err != nil {
			return nil, fmt.Errorf("%w：%w", errArtifactTransfer, err)
		}
		defer body.Close()
		content, err := io.ReadAll(body)
		if err != nil {
			return nil, fmt.Errorf("%w：%w", errArtifactTransfer, err)
		}
		return content, nil
	default:
		return nil, &fs.PathError{Op: "read", Path: rel, Err: fs.ErrNotExist}
	}
}

func (r *reportedOutputs) repositoryPatch(rc domain.RepositoryContext) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if patch := r.patches[rc.WorkspaceDir]; patch != "" {
		return []byte(patch), nil
	}
	return nil, nil
}

// artifactRelPath is the workspace-relative path of a contract output for
// one repository target ("" is the workspace root). ok is false for paths
// that escape the target.
func artifactRelPath(repositoryDir, contractPath string) (string, bool) {
	clean := path.Clean(filepath.ToSlash(strings.TrimSpace(contractPath)))
	if clean == "." || clean == ".." || path.IsAbs(clean) || strings.HasPrefix(clean, "../") {
		return "", false
	}
	if dir := strings.Trim(filepath.ToSlash(strings.TrimSpace(repositoryDir)), "/"); dir != "" {
		return path.Join(dir, clean), true
	}
	return clean, true
}

// artifactOutputFiles lists every workspace-relative path the node's
// contracts resolve to, using the same targets as artifact validation.
func artifactOutputFiles(run domain.Run, node domain.WorkflowNode) []string {
	targets := []domain.RepositoryContext{{}}
	if normalizeExecutionScope(node.ExecutionScope) == domain.ExecutionScopeRepositories {
		targets = run.RepositoryContexts()
	}
	var out []string
	for _, rc := range targets {
		for _, contract := range node.ArtifactOutputs {
			if rel, ok := artifactRelPath(rc.WorkspaceDir, contract.Path); ok {
				out = append(out, rel)
			}
		}
	}
	return out
}

func trackReplayedOutputs(outputs nodeOutputs, run domain.Run, node domain.WorkflowNode) (nodeOutputs, error) {
	nr := run.Nodes[node.ID]
	if nr == nil || nr.Attempt < 2 || len(node.ArtifactOutputs) == 0 {
		return outputs, nil
	}
	// A cancelled execution can leave an output on disk without archiving it.
	paths := artifactOutputFiles(run, node)
	switch out := outputs.(type) {
	case archivedWorkspaceOutputs:
		baseline, err := runtime.SnapshotArtifactOutputs(string(out.workspaceOutputs), paths)
		out.baseline = baseline
		return out, err
	case *reportedOutputs:
		out.previousOutputs = make(map[string]map[string]bool, len(paths))
		for _, path := range paths {
			out.previousOutputs[path] = make(map[string]bool)
		}
		for _, artifact := range run.Artifacts {
			if artifact.NodeID != node.ID || artifact.Attempt >= nr.Attempt || artifact.Name == "repository-patch" {
				continue
			}
			rel, ok := artifactRelPath(artifact.RepositoryDir, artifact.Path)
			if digests := out.previousOutputs[rel]; ok && digests != nil {
				digest := artifact.SHA256
				if digest == "" {
					digest = runtime.WorkspaceContentSHA(artifact.Content)
				}
				digests[digest] = true
			}
		}
	}
	return outputs, nil
}

// runnerArtifactInputs is materializeInputs for an execution machine: the
// same selection and prompt manifest, returned as files for the runner to
// write instead of being written into a control-plane workspace. Repository
// patches are never applied; the runner's checkout is the source of truth.
func runnerArtifactInputs(wf domain.WorkflowDefinition, node domain.WorkflowNode, run domain.Run, stream ...bool) (string, []domain.RunnerInputFile, []string) {
	transfer := len(stream) != 0 && stream[0]
	sources, selected, stale := selectArtifactInputs(wf, node, run)
	var manifest strings.Builder
	var files []domain.RunnerInputFile
	for _, artifact := range selected {
		if artifact.Name == "repository-patch" {
			if !sources[artifact.NodeID] {
				continue
			}
			manifest.WriteString("## " + artifact.NodeID + " / repository-patch (" + artifact.RepositoryDir + ")\n\nNo full diff is stored. The run workspace is the source of truth.\n\n" + repositoryPatchSummary(artifact) + "\n\n")
			continue
		}
		rel := artifactInputRelPath(run, artifact)
		files = append(files, runnerInputFile(artifact, rel, transfer))
		writeInputManifestEntry(&manifest, artifact, rel)
	}
	handoffManifest, handoffFiles := sopHandoffInputs(run, transfer)
	manifest.WriteString(handoffManifest)
	files = append(files, handoffFiles...)
	return strings.TrimSpace(manifest.String()), files, stale
}

func runnerInputFile(artifact domain.Artifact, rel string, stream bool) domain.RunnerInputFile {
	if stream {
		return domain.RunnerInputFile{Path: rel, ArtifactID: artifact.ID, SHA256: artifact.SHA256}
	}
	return domain.RunnerInputFile{Path: rel, Content: artifact.Content}
}

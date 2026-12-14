package runtime

import (
	"context"
	"errors"
	"os"

	"agentflow/internal/domain"
)

var ErrCustomWorkspaceImage = errors.New("only a built-in workspace recipe can be prewarmed")

// PrewarmBuiltInImage uses the same namespace, build lock and reclamation
// protection as a real sandbox. Never run a custom recipe at server startup.
// It doesn't allocate a sandbox slot, mount a repository or create a container.
func (m *Manager) PrewarmBuiltInImage(ctx context.Context, recipe domain.DockerfileDefinition) (cached bool, err error) {
	if !isBuiltInIsolatedDockerfile(recipe) {
		return false, ErrCustomWorkspaceImage
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if m.imageCache.isCached(ctx, recipe) {
		return true, nil
	}
	if err := os.MkdirAll(m.root, 0700); err != nil {
		return false, err
	}
	dir, err := os.MkdirTemp(m.root, ".prewarm-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	_, release, err := m.imageCache.acquire(ctx, dir, recipe)
	if err != nil {
		return false, err
	}
	release()
	return false, nil
}

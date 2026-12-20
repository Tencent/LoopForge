package preview

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/web/previewui"
)

var ErrNoFrontendRepositories = errors.New("绑定的仓库中没有可构建的前端工程")

type repositorySite struct {
	Name         string
	WorkspaceDir string
	OutputDir    string
	Href         string
}

type RepositoryBuild struct {
	workspace string
	source    string
	indexFile string
	sites     []repositorySite
}

// InspectRepositoryBuild runs on the machine holding the workspace. Each
// checkout gets its own detection budget. Nested checkouts belong to their
// own repository, including when one repository is at the workspace root.
func InspectRepositoryBuild(workspace string, plan *domain.RepositoryPreviewBuild) (*RepositoryBuild, error) {
	source, err := SanitizeRelPath(plan.SourcePath)
	if err != nil {
		return nil, err
	}
	index, err := SanitizeRelPath(plan.IndexFile)
	if err != nil {
		return nil, err
	}
	if source != plan.SourcePath || index != plan.IndexFile || strings.SplitN(index, "/", 2)[0] == domain.RepositoryPreviewSitesDir {
		return nil, fmt.Errorf("多仓库预览路径无效：%q / %q", plan.SourcePath, plan.IndexFile)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dirs := make([]string, len(plan.Repositories))
	for i, repo := range plan.Repositories {
		dir := repo.WorkspaceDir
		if dir == "" {
			dir = "."
		}
		if dir != "." && !domain.SafeWorkspaceRelPath(dir) {
			return nil, fmt.Errorf("仓库 %q 的检出路径无效：%q", repo.Name, dir)
		}
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("无法读取仓库 %q 的检出目录 %q", repo.Name, dir)
		}
		dirs[i] = filepath.Join(workspace, filepath.FromSlash(dir))
	}
	build := &RepositoryBuild{workspace: workspace, source: source, indexFile: index}
	for i, repo := range plan.Repositories {
		if found, _ := domain.DetectFrontendProject(dirs[i], dirs...); !found {
			continue
		}
		siteDir := domain.RepositoryPreviewSiteDir(i)
		href := url.URL{Path: strings.Repeat("../", strings.Count(index, "/")) + path.Join(siteDir, index)}
		build.sites = append(build.sites, repositorySite{
			Name:         repo.Name,
			WorkspaceDir: repo.WorkspaceDir,
			OutputDir:    path.Join(source, siteDir),
			Href:         href.EscapedPath(),
		})
	}
	if len(build.sites) == 0 {
		return nil, ErrNoFrontendRepositories
	}
	return build, nil
}

func RepositoryBuildPrompt(lang locale.Language, plan *domain.RepositoryPreviewBuild) string {
	var prompt strings.Builder
	prompt.WriteString(lang.Text("## 多仓库前端预览\n\n逐一检查下列仓库。对每个有前端工程的仓库，安装依赖并执行生产构建或静态导出。每个仓库的静态文件写入对应目录。\n\n",
		"## Frontend previews for multiple repositories\n\nCheck each repository. If it has a frontend, install dependencies, run a production build or static export, and write the static files to the listed directory.\n\n"))
	for i, repo := range plan.Repositories {
		dir := repo.WorkspaceDir
		if dir == "" {
			dir = "."
		}
		out := path.Join(plan.SourcePath, domain.RepositoryPreviewSiteDir(i))
		fmt.Fprintf(&prompt, lang.Text("- 仓库 %q（检出目录 %q）：静态产物目录 %q，入口 %q。\n",
			"- Repository %q (checkout %q), static output %q, entry %q.\n"), repo.Name, dir, out, path.Join(out, plan.IndexFile))
	}
	prompt.WriteString(lang.Text("\n生产构建使用相对资源根，例如 Vite `base: './'`、webpack/rspack `publicPath: 'auto'`。保留入口引用的 JS、CSS 和资源。预览打开时网关拦截 fetch/XHR 并使用用户配置的后端地址。\n\n",
		"\nUse a relative asset base, such as Vite `base: './'` or webpack/rspack `publicPath: 'auto'`. Keep the JS, CSS, and assets referenced by each entry. The preview gateway sends fetch/XHR requests to the configured backend.\n\n"))
	prompt.WriteString(lang.Text("跳过无前端工程的仓库。使用现有代码，不要编造页面、启动开发服务器、修改 git remote 或复制源码、node_modules、.git。逐仓库汇报构建或跳过的结果，构建失败时注明仓库和错误。站点列表由平台生成。\n",
		"Skip repositories without a frontend. Use existing code. Do not invent pages, start development servers, edit Git remotes, or copy source code, node_modules, or .git into the output. Report each build, skip, or error in English. The platform generates the site list.\n"))
	return prompt.String()
}

// PublishIndex verifies every planned entry before making the site list
// available to the ordinary artifact collector and preview finalizer.
func (b *RepositoryBuild) PublishIndex() error {
	root, err := os.OpenRoot(b.workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	var missing []string
	for _, site := range b.sites {
		entry := path.Join(site.OutputDir, b.indexFile)
		info, err := root.Lstat(entry)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			missing = append(missing, fmt.Sprintf("%s（%s）", site.Name, entry))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("以下仓库缺少有效的预览入口：%s", strings.Join(missing, "、"))
	}
	var html bytes.Buffer
	if err := previewui.WriteIndex(&html, b.sites); err != nil {
		return err
	}
	entry := path.Join(b.source, b.indexFile)
	if err := root.MkdirAll(path.Dir(entry), 0o755); err != nil {
		return err
	}
	tmp := path.Join(path.Dir(entry), ".preview-index-"+rand.Text())
	file, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, writeErr := html.WriteTo(file)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return root.Rename(tmp, entry)
}

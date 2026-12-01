package preview

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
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

func RepositoryBuildPrompt(plan *domain.RepositoryPreviewBuild) string {
	var prompt strings.Builder
	prompt.WriteString("## 多仓库前端预览\n\n逐一检查下列仓库。对每个有前端工程的仓库，安装依赖并执行生产构建或静态导出。每个仓库的静态文件写入对应目录。\n\n")
	for i, repo := range plan.Repositories {
		dir := repo.WorkspaceDir
		if dir == "" {
			dir = "."
		}
		out := path.Join(plan.SourcePath, domain.RepositoryPreviewSiteDir(i))
		fmt.Fprintf(&prompt, "- 仓库 %q（检出目录 %q）：静态产物目录 %q，入口 %q。\n", repo.Name, dir, out, path.Join(out, plan.IndexFile))
	}
	prompt.WriteString("\n生产构建使用相对资源根，例如 Vite `base: './'`、webpack/rspack `publicPath: 'auto'`。保留入口引用的 JS、CSS 和资源。预览打开时网关拦截 fetch/XHR 并使用用户配置的后端地址。\n\n")
	prompt.WriteString("跳过无前端工程的仓库。使用现有代码，不要编造页面、启动开发服务器、修改 git remote 或复制源码、node_modules、.git。逐仓库汇报构建或跳过的结果，构建失败时注明仓库和错误。站点列表由平台生成。\n")
	return prompt.String()
}

var repositoryPreviewIndex = template.Must(template.New("repository preview").Parse(`<!doctype html>
<html lang="zh-CN"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>前端预览</title>
<style>
:root { color-scheme: light dark; font: 16px system-ui, sans-serif; }
main { max-width: 600px; margin: 48px auto; padding: 0 24px; }
h1 { font-size: 1.375rem; }
ul { padding: 0; list-style: none; }
li + li { margin-top: 8px; }
a {
  display: block;
  color: inherit;
  border: 1px solid GrayText;
  border-radius: 8px;
  padding: 12px 16px;
  text-decoration: none;
}
a:hover { background: color-mix(in srgb, CanvasText 6%, Canvas); }
small { display: block; color: GrayText; margin-top: 4px; overflow-wrap: anywhere; }
</style></head><body><main><h1>选择预览站点</h1><ul>
{{range .}}<li><a href="{{.Href}}">{{.Name}}{{if .WorkspaceDir}}<small>{{.WorkspaceDir}}</small>{{end}}</a></li>{{end}}
</ul></main></body></html>`))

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
	if err := repositoryPreviewIndex.Execute(&html, b.sites); err != nil {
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

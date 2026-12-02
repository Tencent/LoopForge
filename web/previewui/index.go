// Package previewui renders the platform's site picker for preview links and ZIP exports.
package previewui

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"regexp"
	"strings"
)

//go:embed sites.css
var siteStyles string

//go:embed theme.js
var siteThemeScript string

const presentationStart = "<!-- LoopForge site picker -->"
const presentationEnd = "<!-- /LoopForge site picker -->"

// SiteSearchMinimum is shared by the standalone picker and the Studio dropdown.
const SiteSearchMinimum = 5

var presentation = presentationStart + "\n<style>\n" + siteStyles + "</style>\n<script>\n" + siteThemeScript + "</script>\n" + presentationEnd

var siteIndex = template.Must(template.New("preview sites").Funcs(template.FuncMap{
	"equalFold":    strings.EqualFold,
	"siteNum":      func(i int) string { return fmt.Sprintf("%02d", i+1) },
	"searchable":   func(n int) bool { return n >= SiteSearchMinimum },
	"presentation": func() template.HTML { return template.HTML(presentation) },
}).Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <title>选择预览站点 · LoopForge</title>
{{presentation}}
</head>
<body>
  <main class="site-picker">
    <div class="site-picker-inner">
      <div class="site-picker-topbar">
        <div class="site-picker-brand">
          <svg class="site-picker-logo" viewBox="0 0 64 64" width="20" height="20" aria-hidden="true">
            <defs><linearGradient id="lfPreviewBrandGrad" x1="0" y1="8" x2="0" y2="58" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#3b8eea"/><stop offset="1" stop-color="#8b5cf6"/></linearGradient></defs>
            <g fill="none" stroke="url(#lfPreviewBrandGrad)" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"><path d="M10.5 27 A11.5 11.5 0 0 1 33.5 27 V45"/><circle cx="43.5" cy="45" r="10"/></g>
          </svg>
          <span>LoopForge</span>
          <em>多仓库前端预览</em>
        </div>
        <button type="button" class="site-theme-btn" data-site-theme-toggle aria-label="切换明暗主题" title="切换明暗主题">
          <svg class="icon-sun" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>
          <svg class="icon-moon" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/></svg>
        </button>
      </div>
      <header class="site-picker-head">
        <div class="site-picker-title-row">
          <h1 data-i18n-key="title">选择预览站点</h1>
          <span class="site-picker-count" data-site-count="{{len .}}">{{len .}} 个站点</span>
        </div>
        <p class="site-picker-desc" data-i18n-key="desc">本次运行已构建多个前端仓库，选择任意站点即可进入对应预览。</p>
      </header>
      {{if searchable (len .)}}<label class="site-picker-search">
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
        <input type="search" data-site-search placeholder="搜索仓库名称或目录…" aria-label="搜索预览站点">
      </label>{{end}}
      <ul class="site-grid">
        {{range $i, $s := .}}<li class="site-item">
          <a class="site-card" href="{{$s.Href}}" data-site-href="{{$s.Href}}" data-site-name="{{$s.Name}}"{{if and $s.WorkspaceDir (not (equalFold $s.Name $s.WorkspaceDir))}} data-site-dir="{{$s.WorkspaceDir}}"{{end}}>
            <div class="site-card-top">
              <span class="site-card-icon" aria-hidden="true">
                <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 9h18"/><circle cx="6.5" cy="6.5" r=".75" fill="currentColor" stroke="none"/><circle cx="9.2" cy="6.5" r=".75" fill="currentColor" stroke="none"/></svg>
              </span>
              <span class="site-card-index" aria-hidden="true">{{siteNum $i}}</span>
            </div>
            <div class="site-card-body">
              <strong class="site-card-name">{{$s.Name}}</strong>
              {{if and $s.WorkspaceDir (not (equalFold $s.Name $s.WorkspaceDir))}}<span class="site-card-dir" title="{{$s.WorkspaceDir}}"><svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 17V7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8"/><path d="M3 10h18v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg><code>{{$s.WorkspaceDir}}</code></span>{{end}}
            </div>
            <div class="site-card-foot">
              <span class="site-card-action" data-i18n-key="open">打开预览</span>
              <svg class="site-card-arrow" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14"/><path d="m13 6 6 6-6 6"/></svg>
            </div>
          </a>
        </li>
        {{end}}
      </ul>
      <p class="site-picker-empty" data-site-empty hidden>没有匹配的预览站点</p>
    </div>
  </main>
</body>
</html>`))

// WriteIndex renders a self-contained site picker.
func WriteIndex(w io.Writer, sites any) error {
	return siteIndex.Execute(w, sites)
}

var legacySiteLink = regexp.MustCompile(`(<a href="[^"]*">)([^<]+)<small>([^<]+)</small>`)

// StyleIndex supplies the latest presentation to an index already stored in
// a preview bundle. The original format printed the checkout directory even
// when it matched the repository name.
func StyleIndex(doc string) string {
	if start := strings.Index(doc, presentationStart); start >= 0 {
		if end := strings.Index(doc[start:], presentationEnd); end >= 0 {
			return doc[:start] + presentation + doc[start+end+len(presentationEnd):]
		}
	}
	doc = legacySiteLink.ReplaceAllStringFunc(doc, func(link string) string {
		parts := legacySiteLink.FindStringSubmatch(link)
		if strings.EqualFold(strings.TrimSpace(parts[2]), strings.TrimSpace(parts[3])) {
			return parts[1] + parts[2]
		}
		return link
	})
	if end := strings.Index(doc, "</head>"); end >= 0 {
		return doc[:end] + presentation + doc[end:]
	}
	return doc
}

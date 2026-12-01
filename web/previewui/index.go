// Package previewui renders the platform's site picker for preview links and ZIP exports.
package previewui

import (
	_ "embed"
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

var presentation = presentationStart + "\n<style>\n" + siteStyles + "</style>\n<script>\n" + siteThemeScript + "</script>\n" + presentationEnd

var siteIndex = template.Must(template.New("preview sites").Funcs(template.FuncMap{
	"equalFold":    strings.EqualFold,
	"presentation": func() template.HTML { return template.HTML(presentation) },
}).Parse(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>选择预览站点</title>
{{presentation}}
</head>
<body>
  <main>
    <h1>选择预览站点</h1>
    <ul>
      {{range .}}<li><a href="{{.Href}}">{{.Name}}{{if and .WorkspaceDir (not (equalFold .Name .WorkspaceDir))}}<small>{{.WorkspaceDir}}</small>{{end}}</a></li>
      {{end}}
    </ul>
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

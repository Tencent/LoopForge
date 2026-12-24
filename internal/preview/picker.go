package preview

import (
	"net/url"
	"path"
	"strings"

	"agentflow/internal/domain"
	"agentflow/web/previewui"

	htmltoken "golang.org/x/net/html"
)

func rewriteRepositoryPicker(body []byte, prefix, entry string) []byte {
	doc := previewui.StyleIndex(string(body))
	base := url.URL{Path: path.Join(prefix, path.Dir(entry))}
	doc = injectBaseTag(rewritePickerLinks(doc, prefix), base.EscapedPath())
	return []byte(rewriteRootRelativeRefs(doc, prefix))
}

// Archived links are relative to the offline entry file. Use the site's
// canonical gateway path when serving the picker, independent of its location.
func rewritePickerLinks(doc, prefix string) string {
	tokens := htmltoken.NewTokenizer(strings.NewReader(doc))
	var out strings.Builder
	out.Grow(len(doc))
	for {
		kind := tokens.Next()
		if kind == htmltoken.ErrorToken {
			return out.String()
		}
		raw := string(tokens.Raw())
		if kind == htmltoken.StartTagToken || kind == htmltoken.SelfClosingTagToken {
			tag := tokens.Token()
			if tag.Data == "a" {
				for i, attr := range tag.Attr {
					if attr.Key != "href" {
						continue
					}
					if href := pickerSiteURL(attr.Val, prefix); href != "" {
						tag.Attr[i].Val = href
						raw = tag.String()
					}
					break
				}
			}
		}
		out.WriteString(raw)
	}
}

func pickerSiteURL(href, prefix string) string {
	link, err := url.Parse(strings.TrimSpace(href))
	if err != nil || link.IsAbs() || link.Host != "" {
		return ""
	}
	_, tail, found := strings.Cut("/"+path.Clean(link.Path), "/"+domain.RepositoryPreviewSitesDir+"/")
	if !found {
		return ""
	}
	site := repositoryPreviewSite(domain.RepositoryPreviewSitesDir + "/" + tail)
	if site == "" {
		return ""
	}
	link.Path, link.RawPath = prefix+"/"+site+"/", ""
	return link.String()
}

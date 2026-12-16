package botinteraction

import (
	"encoding/json"
	"sort"
	"strings"
)

// feishuPostText turns a Feishu rich-text (post) message body into plain text.
//
// A post body is either {"title","content":[[segments]]} or a localized map
// ({"zh_cn":{...}}). Each segment is a text, a (link), at (mention), img, or a
// media/file attachment. The readable text is joined paragraph by paragraph;
// links keep their text, mentions are dropped the same way the plain-text path
// strips mention placeholders, and attachments are not fetched — a trailing
// note says how many were skipped so a message made only of them is not
// silently discarded.
func feishuPostText(content string) string {
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &raw) != nil {
		return ""
	}
	// Post bodies from the receive event carry "content" at the top level; a
	// localized payload nests it under a locale key. Prefer Chinese and English,
	// then fall back to any remaining locale that carries content so an
	// unexpected default locale does not turn into a silently dropped message.
	if _, ok := raw["content"]; !ok {
		// One ordered candidate list: preferred locales first, then the rest
		// sorted for determinism.
		keys := []string{"zh_cn", "en_us"}
		rest := make([]string, 0, len(raw))
		for key := range raw {
			if key != "zh_cn" && key != "en_us" {
				rest = append(rest, key)
			}
		}
		sort.Strings(rest)
		keys = append(keys, rest...)
		for _, key := range keys {
			if inner, ok := feishuLocaleContent(raw, key); ok {
				raw = inner
				break
			}
		}
	}
	var title string
	_ = json.Unmarshal(raw["title"], &title)
	var paragraphs [][]struct {
		Tag  string `json:"tag"`
		Text string `json:"text"`
		Href string `json:"href"`
	}
	_ = json.Unmarshal(raw["content"], &paragraphs)

	var b strings.Builder
	if title = strings.TrimSpace(title); title != "" {
		b.WriteString(title)
	}
	images, attachments := 0, 0
	for _, paragraph := range paragraphs {
		var line strings.Builder
		for _, seg := range paragraph {
			switch seg.Tag {
			case "text":
				line.WriteString(seg.Text)
			case "a":
				// Keep the visible text and the target so a link is not lost,
				// falling back to the URL when the display text is empty.
				line.WriteString(seg.Text)
				if seg.Href != "" {
					if seg.Text == "" {
						line.WriteString(seg.Href)
					} else {
						line.WriteString(" (" + seg.Href + ")")
					}
				}
			case "at":
				// Mentions are dropped, matching the plain-text path which
				// strips mention placeholders instead of keeping names.
			case "img":
				images++
			case "media", "file":
				attachments++
			default:
				// Other inline tags (emotion, hr, code_block …) carry no
				// attachment; keep any readable text instead of claiming a
				// skipped attachment.
				line.WriteString(seg.Text)
			}
		}
		if s := strings.TrimSpace(line.String()); s != "" {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(s)
		}
	}
	out := strings.TrimSpace(b.String())
	var notes []string
	if images > 0 {
		notes = append(notes, "（图片暂未读取）")
	}
	if attachments > 0 {
		notes = append(notes, "（暂未读取的附件）")
	}
	if len(notes) > 0 {
		if out != "" {
			out += "\n"
		}
		out += strings.Join(notes, "\n")
	}
	return out
}

// feishuLocaleContent returns the inner document of one locale key when it
// carries a "content" list.
func feishuLocaleContent(raw map[string]json.RawMessage, key string) (map[string]json.RawMessage, bool) {
	v, ok := raw[key]
	if !ok {
		return nil, false
	}
	var inner map[string]json.RawMessage
	if json.Unmarshal(v, &inner) != nil {
		return nil, false
	}
	// Require a non-empty content list: an empty locale must not shadow a
	// later candidate that actually carries text.
	var paragraphs [][]json.RawMessage
	if json.Unmarshal(inner["content"], &paragraphs) != nil || len(paragraphs) == 0 {
		return nil, false
	}
	return inner, true
}

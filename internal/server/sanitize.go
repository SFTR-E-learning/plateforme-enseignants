package server

import (
	"html"
	"regexp"
	"strings"
)

// dangerousTags are removed with their whole body: the element never survives
// sanitising, whatever it contains.
var dangerousTags = []string{
	"script", "style", "iframe", "object", "embed", "form", "input", "button",
	"link", "meta", "svg", "math", "template", "noscript",
}

func buildStripRe() *regexp.Regexp {
	alt := make([]string, 0, len(dangerousTags)*2)
	for _, t := range dangerousTags {
		alt = append(alt, "<"+t+`(?:\s[^>]*)?>.*?</`+t+">")
		alt = append(alt, "<"+t+`(?:\s[^>]*)?/?>`)
	}
	return regexp.MustCompile(`(?is)` + strings.Join(alt, "|"))
}

var (
	tagRe     = regexp.MustCompile(`(?is)<(/?)([a-z0-9]+)([^>]*)>`)
	attrRe    = regexp.MustCompile(`(?is)([a-z0-9-]+)\s*=\s*("([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	striptag  = buildStripRe()
	commentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// allowedTags is the whitelist for the rich text coming from the editor.
var allowedTags = map[string]bool{
	"p": true, "br": true, "b": true, "strong": true, "i": true, "em": true,
	"u": true, "s": true, "h2": true, "h3": true, "h4": true,
	"ul": true, "ol": true, "li": true, "blockquote": true,
	"a": true, "img": true, "div": true, "span": true, "figure": true,
	"figcaption": true, "code": true, "pre": true, "hr": true, "table": true,
	"thead": true, "tbody": true, "tr": true, "td": true, "th": true,
}

var allowedAttrs = map[string]bool{"href": true, "src": true, "alt": true, "title": true, "target": true, "rel": true}

func safeURL(u string) bool {
	s := strings.ToLower(strings.TrimSpace(strings.Trim(u, "'\"")))
	// protocol-relative ("//evil.example") and any backslash lookalike point
	// at another host, not at a path of this site.
	if strings.HasPrefix(s, "//") || strings.Contains(s, "\\") {
		return false
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") {
		return true
	}
	return false
}

// SanitizeHTML keeps a small whitelist of tags/attributes for the lesson plan
// rich text. Event handlers (on*) and javascript: URLs are dropped.
func SanitizeHTML(in string) string {
	s := commentRe.ReplaceAllString(in, "")
	s = striptag.ReplaceAllString(s, "")
	s = tagRe.ReplaceAllStringFunc(s, func(m string) string {
		g := tagRe.FindStringSubmatch(m)
		if g == nil {
			return ""
		}
		closing, name, rawAttrs := g[1], strings.ToLower(g[2]), g[3]
		if !allowedTags[name] {
			return ""
		}
		var b strings.Builder
		b.WriteString("<")
		b.WriteString(closing)
		b.WriteString(name)
		for _, am := range attrRe.FindAllStringSubmatch(rawAttrs, -1) {
			attr := strings.ToLower(am[1])
			val := am[3]
			if val == "" {
				val = am[4]
			}
			if val == "" {
				val = am[5]
			}
			if strings.HasPrefix(attr, "on") || !allowedAttrs[attr] || attr == "rel" {
				continue
			}
			if (attr == "href" || attr == "src") && !safeURL(val) {
				continue
			}
			b.WriteString(" ")
			b.WriteString(attr)
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(val))
			b.WriteString(`"`)
		}
		if name == "a" && closing == "" {
			b.WriteString(` rel="noopener noreferrer"`)
		}
		b.WriteString(">")
		return b.String()
	})
	return s
}

// Plain truncates text and strips every tag.
func Plain(in string) string {
	s := striptag.ReplaceAllString(in, "")
	s = tagRe.ReplaceAllString(s, "")
	// No unescaping here: the stripper runs on the raw string, so decoding
	// entities afterwards could hand back markup that was never stripped.
	return strings.TrimSpace(s)
}

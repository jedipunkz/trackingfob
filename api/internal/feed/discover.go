package feed

import (
	"bytes"
	"net/url"
	"strings"

	xhtml "golang.org/x/net/html"
)

// feedTypes are the <link type> values recognized as feeds.
var feedTypes = map[string]bool{
	"application/rss+xml":   true,
	"application/atom+xml":  true,
	"application/feed+json": true,
	"application/rdf+xml":   true,
}

// DiscoverFeedLinks returns the absolute URLs of
// <link rel="alternate" type="application/rss+xml|atom+xml|feed+json"> in an
// HTML document, deduplicated in document order.
func DiscoverFeedLinks(doc []byte, base string) []string {
	return findLinks(doc, base, func(rel, typ string) bool {
		return hasToken(rel, "alternate") && feedTypes[typ]
	})
}

// DiscoverRelLinks returns the absolute URLs of <link rel="<rel>"> elements.
func DiscoverRelLinks(doc []byte, base, rel string) []string {
	return findLinks(doc, base, func(r, _ string) bool { return hasToken(r, rel) })
}

func hasToken(list, tok string) bool {
	for f := range strings.FieldsSeq(strings.ToLower(list)) {
		if f == tok {
			return true
		}
	}
	return false
}

func findLinks(doc []byte, base string, match func(rel, typ string) bool) []string {
	b, err := url.Parse(base)
	if err != nil {
		return nil
	}
	z := xhtml.NewTokenizer(bytes.NewReader(doc))
	seen := map[string]bool{}
	var out []string
	for {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			return out
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			if string(name) == "body" {
				// <link> elements live in <head>; stop at the body for speed.
				return out
			}
			if string(name) != "link" || !hasAttr {
				continue
			}
			var rel, typ, href string
			for {
				k, v, more := z.TagAttr()
				switch string(k) {
				case "rel":
					rel = string(v)
				case "type":
					typ = strings.ToLower(strings.TrimSpace(strings.SplitN(string(v), ";", 2)[0]))
				case "href":
					href = strings.TrimSpace(string(v))
				}
				if !more {
					break
				}
			}
			if href == "" || !match(rel, typ) {
				continue
			}
			ref, err := url.Parse(href)
			if err != nil {
				continue
			}
			abs := b.ResolveReference(ref)
			if abs.Scheme != "http" && abs.Scheme != "https" {
				continue
			}
			s := abs.String()
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
}

// ExtractLinks returns the absolute http(s) URLs of every <a href> in an HTML
// fragment or document.
func ExtractLinks(doc, base string) []string {
	b, _ := url.Parse(base)
	z := xhtml.NewTokenizer(strings.NewReader(doc))
	var out []string
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			return out
		}
		if tt != xhtml.StartTagToken && tt != xhtml.SelfClosingTagToken {
			continue
		}
		name, hasAttr := z.TagName()
		if string(name) != "a" || !hasAttr {
			continue
		}
		for {
			k, v, more := z.TagAttr()
			if string(k) == "href" {
				if u, err := url.Parse(strings.TrimSpace(string(v))); err == nil {
					if b != nil {
						u = b.ResolveReference(u)
					}
					if (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
						out = append(out, u.String())
					}
				}
			}
			if !more {
				break
			}
		}
	}
}

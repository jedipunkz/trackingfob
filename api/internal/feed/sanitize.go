// Package feed fetches, parses, sanitizes and stores feeds (docs/design.md 4.6).
package feed

import (
	"bytes"
	"html"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// MaxSummaryRunes bounds the plain-text summary stored with each entry.
const MaxSummaryRunes = 500

// Sanitizer cleans entry HTML. It is safe for concurrent use.
type Sanitizer struct {
	policy *bluemonday.Policy
	strict *bluemonday.Policy
}

// NewSanitizer returns the policy used for entry bodies: bluemonday's UGC
// policy with links forced to rel="nofollow noreferrer noopener" and
// target="_blank". <a href> is kept so that link analysis (4.7.2) works.
func NewSanitizer() *Sanitizer {
	p := bluemonday.UGCPolicy()
	p.RequireNoFollowOnLinks(true)
	p.RequireNoReferrerOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	p.RequireParseableURLs(true)
	p.AllowURLSchemes("http", "https", "mailto")
	return &Sanitizer{policy: p, strict: bluemonday.StrictPolicy()}
}

// Sanitize resolves relative URLs against base and removes unsafe markup.
func (s *Sanitizer) Sanitize(fragment, base string) string {
	if strings.TrimSpace(fragment) == "" {
		return ""
	}
	return strings.TrimSpace(s.policy.Sanitize(ResolveURLs(fragment, base)))
}

// PlainText strips all markup and collapses whitespace.
func (s *Sanitizer) PlainText(fragment string) string {
	t := s.strict.Sanitize(fragment)
	t = html.UnescapeString(t)
	return strings.Join(strings.Fields(t), " ")
}

// Summary returns a plain-text summary truncated to MaxSummaryRunes.
func (s *Sanitizer) Summary(fragment string) string {
	return truncateRunes(s.PlainText(fragment), MaxSummaryRunes)
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n])) + "…"
}

// ResolveURLs rewrites relative href/src attributes to absolute URLs.
func ResolveURLs(fragment, base string) string {
	b, err := url.Parse(base)
	if err != nil || b.Scheme == "" || b.Host == "" {
		return fragment
	}
	ctx := &xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), ctx)
	if err != nil {
		return fragment
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			for i, a := range n.Attr {
				if a.Key == "href" || a.Key == "src" {
					if ref, err := url.Parse(strings.TrimSpace(a.Val)); err == nil {
						n.Attr[i].Val = b.ResolveReference(ref).String()
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	var buf bytes.Buffer
	for _, n := range nodes {
		walk(n)
		if err := xhtml.Render(&buf, n); err != nil {
			return fragment
		}
	}
	return buf.String()
}

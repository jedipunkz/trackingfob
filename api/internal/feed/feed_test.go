package feed

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSanitize(t *testing.T) {
	s := NewSanitizer()
	in := `<p onclick="x()">Hi <script>alert(1)</script><a href="/post/1">rel</a>
<a href="https://example.org/x">abs</a><a href="javascript:alert(1)">js</a>
<img src="img.png" onerror="x()"><iframe src="https://evil"></iframe><style>body{}</style></p>`
	out := s.Sanitize(in, "https://blog.example.com/feed.xml")
	for _, bad := range []string{"<script", "onclick", "onerror", "javascript:", "<iframe", "<style"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q: %s", bad, out)
		}
	}
	for _, want := range []string{
		`href="https://blog.example.com/post/1"`,
		`href="https://example.org/x"`,
		`src="https://blog.example.com/img.png"`,
		`nofollow`, `noreferrer`, `noopener`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q: %s", want, out)
		}
	}
}

func TestPlainTextAndSummary(t *testing.T) {
	s := NewSanitizer()
	if got := s.PlainText("<p>Hello&nbsp;<b>world</b> &amp;\n  friends</p>"); got != "Hello world & friends" {
		t.Errorf("PlainText = %q", got)
	}
	long := strings.Repeat("あ", 600)
	if got := s.Summary(long); len([]rune(got)) != MaxSummaryRunes+1 {
		t.Errorf("Summary rune length = %d", len([]rune(got)))
	}
}

func TestDiscoverFeedLinks(t *testing.T) {
	doc := `<!doctype html><html><head>
<link rel="stylesheet" href="/s.css">
<link rel="alternate" type="application/rss+xml" href="/feed.xml" title="RSS">
<link rel="alternate" type="application/atom+xml" href="https://example.com/atom.xml">
<link rel="Alternate" type="application/feed+json; charset=utf-8" href="feed.json">
<link rel="alternate" type="text/html" href="/ja/">
<link rel="alternate" type="application/rss+xml" href="/feed.xml">
<link rel="alternate" type="application/rss+xml" href="javascript:x">
<link rel="blogroll" type="text/x-opml" href="/blogroll.opml">
</head><body><link rel="alternate" type="application/rss+xml" href="/ignored.xml"></body></html>`
	got := DiscoverFeedLinks([]byte(doc), "https://example.com/blog/")
	want := []string{"https://example.com/feed.xml", "https://example.com/atom.xml", "https://example.com/blog/feed.json"}
	if !slices.Equal(got, want) {
		t.Errorf("DiscoverFeedLinks = %v, want %v", got, want)
	}
	if got := DiscoverRelLinks([]byte(doc), "https://example.com/", "blogroll"); !slices.Equal(got, []string{"https://example.com/blogroll.opml"}) {
		t.Errorf("DiscoverRelLinks = %v", got)
	}
	if got := DiscoverFeedLinks([]byte("<html><head></head><body>none</body></html>"), "https://x.test/"); len(got) != 0 {
		t.Errorf("expected no links, got %v", got)
	}
}

func TestExtractLinks(t *testing.T) {
	got := ExtractLinks(`<a href="https://a.example/x">a</a> <a href="/rel">r</a> <a href="mailto:x@y">m</a> <a>n</a>`, "https://base.example/p/")
	want := []string{"https://a.example/x", "https://base.example/rel"}
	if !slices.Equal(got, want) {
		t.Errorf("ExtractLinks = %v, want %v", got, want)
	}
}

func TestNormalizeURL(t *testing.T) {
	tests := map[string]string{
		"HTTPS://Example.COM:443/Feed#frag": "https://example.com/Feed",
		"http://example.com:80":             "http://example.com/",
		"example.com/rss":                   "https://example.com/rss",
		"https://example.com:8443/x?a=1":    "https://example.com:8443/x?a=1",
	}
	for in, want := range tests {
		got, err := NormalizeURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://example.com/", "https://user:pw@example.com/", "https://"} {
		if _, err := NormalizeURL(bad); err == nil {
			t.Errorf("NormalizeURL(%q) succeeded", bad)
		}
	}
}

const rssDoc = `<?xml version="1.0"?>
<rss version="2.0"><channel><title>Example &amp; Co</title><link>https://example.com/</link><ttl>120</ttl>
<item><title>With guid</title><link>/a</link><guid>id-1</guid><pubDate>Mon, 07 Dec 2026 10:00:00 GMT</pubDate>
<description>&lt;p&gt;Hello &lt;a href="/x"&gt;link&lt;/a&gt;&lt;/p&gt;</description><author>alice@example.com (Alice)</author></item>
<item><title>No guid</title><link>https://example.com/b</link><pubDate>Tue, 08 Dec 2026 10:00:00 GMT</pubDate></item>
<item><title>Nothing</title><pubDate>Wed, 09 Dec 2026 10:00:00 GMT</pubDate></item>
<item><title>Too old</title><guid>old</guid><pubDate>Wed, 01 Jan 2020 10:00:00 GMT</pubDate></item>
<item><title>Duplicate</title><guid>id-1</guid></item>
</channel></rss>`

func TestParseAndItems(t *testing.T) {
	f, err := Parse([]byte(rssDoc))
	if err != nil {
		t.Fatal(err)
	}
	if ttl := RSSTTL([]byte(rssDoc), f); ttl != 2*time.Hour {
		t.Errorf("ttl = %v", ttl)
	}
	s := NewSanitizer()
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	items := s.Items(f, "https://example.com/feed.xml", now, now.AddDate(0, 0, -180))
	if len(items) != 3 {
		t.Fatalf("got %d items: %+v", len(items), items)
	}
	if items[0].GUID != "id-1" || items[0].URL != "https://example.com/a" || items[0].Author == nil ||
		*items[0].Summary != "Hello link" || !strings.Contains(*items[0].ContentHTML, `href="https://example.com/x"`) {
		t.Errorf("item 0 = %+v", items[0])
	}
	if items[1].GUID != "https://example.com/b" {
		t.Errorf("item 1 guid = %q, want URL fallback", items[1].GUID)
	}
	if !strings.HasPrefix(items[2].GUID, "sha256:") || items[2].URL != "" {
		t.Errorf("item 2 = %+v, want hash guid", items[2])
	}
	if _, err := Parse([]byte("<html><body>hi</body></html>")); err == nil {
		t.Error("HTML parsed as feed")
	}
	atom := `<?xml version="1.0" encoding="utf-8"?><feed xmlns="http://www.w3.org/2005/Atom"><title>A</title>
<entry><title>E</title><id>urn:1</id><updated>2026-12-10T00:00:00Z</updated><link href="https://a.example/e"/></entry></feed>`
	if _, err := Parse([]byte(atom)); err != nil {
		t.Errorf("atom: %v", err)
	}
	jf := `{"version":"https://jsonfeed.org/version/1.1","title":"J","items":[{"id":"1","url":"https://j.example/1","content_text":"x"}]}`
	if _, err := Parse([]byte(jf)); err != nil {
		t.Errorf("json feed: %v", err)
	}
}

func TestIntervalAndBackoff(t *testing.T) {
	f, _ := Parse([]byte(rssDoc))
	// Items are a day apart, which is above the 6h cap.
	if got := Interval(f, 0); got != MaxInterval {
		t.Errorf("Interval = %v", got)
	}
	if got := Interval(nil, 0); got != DefaultInterval {
		t.Errorf("Interval(nil) = %v", got)
	}
	if got := Interval(nil, time.Minute); got != DefaultInterval {
		t.Errorf("small ttl = %v", got)
	}
	want := []time.Duration{30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 8 * time.Hour, 16 * time.Hour, 24 * time.Hour, 24 * time.Hour}
	for i, w := range want {
		if got := Backoff(i + 1); got != w {
			t.Errorf("Backoff(%d) = %v, want %v", i+1, got, w)
		}
	}
	if Backoff(100) != MaxBackoff {
		t.Error("Backoff not capped")
	}
}

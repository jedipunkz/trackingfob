package opml

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const sample = `<?xml version="1.0" encoding="UTF-8"?>
<opml version="1.0"><head><title>subs</title></head><body>
  <outline text="Tech" title="Tech">
    <outline text="Go Blog" type="rss" xmlUrl="https://go.dev/blog/feed.atom" htmlUrl="https://go.dev/blog"/>
    <outline text="Nested">
      <outline text="Deep" type="rss" xmlUrl="https://deep.example/rss"/>
    </outline>
  </outline>
  <outline text="Loose &amp; Free" type="rss" xmlUrl="https://loose.example/feed"/>
  <outline text="No URL"/>
</body></opml>`

func TestParse(t *testing.T) {
	items, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := []Item{
		{Folder: "Tech", Title: "Go Blog", XMLURL: "https://go.dev/blog/feed.atom", HTMLURL: "https://go.dev/blog"},
		{Folder: "Tech", Title: "Deep", XMLURL: "https://deep.example/rss"},
		{Folder: "", Title: "Loose & Free", XMLURL: "https://loose.example/feed"},
	}
	if !slices.Equal(items, want) {
		t.Errorf("Parse = %+v\nwant %+v", items, want)
	}
	if _, err := Parse([]byte("not xml")); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := Parse([]byte(`<?xml version="1.0" encoding="ISO-8859-1"?><opml><body/></opml>`)); err != nil {
		t.Errorf("non-UTF-8 declaration rejected: %v", err)
	}
}

func TestExportRoundTrip(t *testing.T) {
	out, err := Export("trackingfob", []Folder{{Name: "Tech <&>", Feeds: []Feed{{Title: "Go", XMLURL: "https://go.dev/feed", HTMLURL: "https://go.dev/"}}}},
		[]Feed{{Title: "U", XMLURL: "https://u.example/rss"}}, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "<?xml") || !strings.Contains(s, `xmlUrl="https://go.dev/feed"`) || !strings.Contains(s, "Tech &lt;&amp;&gt;") {
		t.Fatalf("unexpected export: %s", s)
	}
	items, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	want := []Item{{Folder: "Tech <&>", Title: "Go", XMLURL: "https://go.dev/feed", HTMLURL: "https://go.dev/"}, {Title: "U", XMLURL: "https://u.example/rss"}}
	if !slices.Equal(items, want) {
		t.Errorf("round trip = %+v", items)
	}
}

package discovery

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/db"
)

func TestSiteKey(t *testing.T) {
	k := NewSiteKeyer(nil, nil)
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"https://www.Example.com/blog/post?x=1", "example.com", true},
		{"http://blog.example.com:8080/a", "blog.example.com:8080", true},
		{"https://example.com:443/", "example.com", true},
		{"https://note.com/alice/n/n123", "note.com/alice", true},
		{"https://zenn.dev/bob/articles/x", "zenn.dev/bob", true},
		{"https://qiita.com/carol/items/1", "qiita.com/carol", true},
		{"https://medium.com/@dave/post-1", "medium.com/@dave", true},
		{"https://zenn.dev/", "", false},
		{"https://alice.hatenablog.com/entry/1", "alice.hatenablog.com", true},
		{"mailto:x@example.com", "", false},
		{"not a url", "", false},
	}
	for _, tt := range tests {
		got, ok := k.Key(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Key(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
	for _, ex := range []string{"x.com", "mobile.twitter.com", "amazon.co.jp", "www.amazon.com", "google.com", "t.co", "ja.wikipedia.org", "github.com", "b.hatena.ne.jp"} {
		if !k.Excluded(ex) {
			t.Errorf("%s should be excluded", ex)
		}
	}
	for _, in := range []string{"example.com", "note.com/alice", "googleblog.example.com", "amazon.example.co.uk.blog.example"} {
		if k.Excluded(in) {
			t.Errorf("%s should not be excluded", in)
		}
	}
	custom := NewSiteKeyer([]string{"platform.example"}, []string{"blocked.example"})
	if got, _ := custom.Key("https://platform.example/u/x"); got != "platform.example/u" {
		t.Errorf("custom platform key = %q", got)
	}
	if !custom.Excluded("sub.blocked.example") || custom.Excluded("x.com") {
		t.Error("custom exclusion list not applied")
	}
}

func TestLinkAnalysis(t *testing.T) {
	k := NewSiteKeyer(nil, nil)
	fa, fb, fc := uuid.New(), uuid.New(), uuid.New()
	feedSites := map[uuid.UUID]map[string]bool{fa: {"a.example": true}, fb: {"b.example": true}, fc: {"c.example": true}}
	articles := []Article{
		{FeedID: fa, URL: "https://a.example/1", HTML: `<a href="https://shared.example/x">s</a><a href="https://shared.example/y">dup</a><a href="/self">self</a><a href="https://twitter.com/x">tw</a>`},
		{FeedID: fb, URL: "https://b.example/1", HTML: `<a href="https://www.shared.example/z">s</a><a href="https://single.example/">one</a>`, Read: true},
		{FeedID: fc, URL: "https://c.example/1", HTML: `<a href="https://starred.example/">st</a><a href="https://subscribed.example/">sub</a>`, Starred: true},
		{FeedID: fc, URL: "https://c.example/2", HTML: `<a href="https://note.com/alice/n/1">n</a>`},
		{FeedID: fa, URL: "https://a.example/2", HTML: `<a href="https://note.com/alice/n/2">n</a>`},
	}
	sites := LinkAnalysis(k, articles, feedSites, map[string]bool{"subscribed.example": true})
	var keys []string
	for key := range sites {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"note.com/alice", "shared.example", "starred.example"}) {
		t.Fatalf("sites = %v", keys)
	}
	sh := sites["shared.example"]
	if len(sh.LinkFeeds) != 2 || sh.WeightedLinks != 2.5 || sh.StarredLink {
		t.Errorf("shared = %+v", sh)
	}
	if !sites["starred.example"].StarredLink || sites["starred.example"].WeightedLinks != 3 {
		t.Errorf("starred = %+v", sites["starred.example"])
	}
	if got := sh.Sources(); !slices.Equal(got, []string{"link"}) {
		t.Errorf("sources = %v", got)
	}
	p := sites.Prioritized(2)
	if len(p) != 2 || p[0].Key != "shared.example" {
		t.Errorf("prioritized = %v %v", p[0].Key, p[1].Key)
	}
}

func TestScoring(t *testing.T) {
	if Mention(2, 1, 0) != 1 || Mention(1, 0, 1) != 0.5 || Mention(0, 0, 0) != 0 || Mention(5, 5, 5) != 1 {
		t.Error("Mention")
	}
	if Frequency(15) != 0.5 || Frequency(60) != 1 {
		t.Error("Frequency")
	}
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	if Recency(now, now) != 1 || Recency(now.AddDate(0, 0, -15), now) != 0.5 || Recency(now.AddDate(0, 0, -45), now) != 0 {
		t.Error("Recency")
	}
	if got := Score(1, 1, 1, 1); math.Abs(got-1) > 1e-9 {
		t.Errorf("Score(1,1,1,1) = %v", got)
	}
	if got := Score(0.5, 0, 1, 0); math.Abs(got-0.35) > 1e-9 {
		t.Errorf("Score = %v", got)
	}
	sim, terms := Cosine(map[string]float64{"go": 1, "rust": 1}, map[string]float64{"go": 2, "rust": 1, "python": 2}, 5)
	if math.Abs(sim-3/(math.Sqrt(2)*3)) > 1e-9 || !slices.Equal(terms, []string{"go", "rust"}) {
		t.Errorf("Cosine = %v %v", sim, terms)
	}
	if s, _ := Cosine(map[string]float64{}, map[string]float64{"a": 1}, 5); s != 0 {
		t.Error("empty cosine")
	}
}

func TestInterestVector(t *testing.T) {
	terms := []db.InterestTerm{
		{Term: "p1", Mode: "pinned"}, {Term: "a1", Mode: "auto", Weight: 1}, {Term: "x", Mode: "excluded", Weight: 1},
		{Term: "a3", Mode: "auto", Weight: 0.5}, {Term: "a2", Mode: "auto", Weight: 0.8}, {Term: "a4", Mode: "auto", Weight: 0.4},
		{Term: "a5", Mode: "auto", Weight: 0.3},
	}
	vec, q := InterestVector(terms)
	if !slices.Equal(q, []string{"p1", "a1", "a2", "a3", "a4"}) {
		t.Errorf("queries = %v", q)
	}
	if _, ok := vec["x"]; ok || vec["p1"] != 1 || len(vec) != 6 {
		t.Errorf("vector = %v", vec)
	}
}

func TestExternalTermHelpers(t *testing.T) {
	if !IsASCIITerm("rust") || IsASCIITerm("機械学習") || IsASCIITerm("") {
		t.Error("IsASCIITerm")
	}
	if MastodonTag("machine learning!") != "machinelearning" || MastodonTag("機械 学習") != "機械学習" {
		t.Error("MastodonTag")
	}
}

func TestBudget(t *testing.T) {
	now := time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC) // 10:00 JST
	b := &Budget{
		Now: func() time.Time { return now },
		Load: func(_ context.Context, since time.Time) (map[string]int, error) {
			if !since.Equal(time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)) {
				t.Errorf("Load since = %v", since)
			}
			return map[string]int{"hn": 48}, nil
		},
	}
	ctx := context.Background()
	if err := b.Take(ctx, "hn", 50, 0); err != nil {
		t.Fatal(err)
	}
	if err := b.Take(ctx, "hn", 50, 0); err != nil {
		t.Fatal(err)
	}
	if err := b.Take(ctx, "hn", 50, 0); !errors.Is(err, errBudgetExhausted) {
		t.Fatalf("want exhausted, got %v", err)
	}
	if err := b.Take(ctx, "hatena", 25, 0); err != nil {
		t.Fatal(err)
	}
	b.Stop("hatena")
	if err := b.Take(ctx, "hatena", 25, 0); !errors.Is(err, errSourceStopped) {
		t.Fatalf("want stopped, got %v", err)
	}
	// Next JST day resets counters and stops.
	now = now.Add(24 * time.Hour)
	b.Load = nil
	if err := b.Take(ctx, "hatena", 25, 0); err != nil || b.Used("hatena") != 1 {
		t.Fatalf("after rollover: %v used=%d", err, b.Used("hatena"))
	}
	// Pacing waits for the interval.
	start := time.Now()
	_ = b.Take(ctx, "pace", 10, 150*time.Millisecond)
	_ = b.Take(ctx, "pace", 10, 150*time.Millisecond)
	if time.Since(start) < 140*time.Millisecond {
		t.Error("pacing not applied")
	}
}

func TestUserOffset(t *testing.T) {
	for range 100 {
		if d := UserOffset(uuid.New()); d < 0 || d >= 30*time.Minute {
			t.Fatalf("offset %v", d)
		}
	}
}

package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
	"github.com/jedipunkz/trackingfob/api/internal/testdb"
)

func rssDoc(title, link string, items ...string) string {
	return fmt.Sprintf(`<?xml version="1.0"?><rss version="2.0"><channel><title>%s</title><link>%s</link>%s</channel></rss>`,
		title, link, strings.Join(items, ""))
}

func rssItem(title, link, desc string, t time.Time) string {
	return fmt.Sprintf(`<item><title>%s</title><link>%s</link><guid>%s</guid><pubDate>%s</pubDate><description>%s</description></item>`,
		title, link, link, t.Format(time.RFC1123Z), desc)
}

// site starts a test site whose handler may refer to its own URL.
func site(t *testing.T, h func(base string) http.HandlerFunc) (*httptest.Server, string) {
	t.Helper()
	var base string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h(base)(w, r) }))
	t.Cleanup(srv.Close)
	base = srv.URL
	return srv, base
}

func hostOf(base string) string {
	u, _ := url.Parse(base)
	return u.Host
}

func TestRunnerEndToEnd(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := db.New(pool)
	hnInterval, mastodonInterval, hatenaInterval = 0, 0, 0
	now := time.Now().UTC()

	// C: linked from two subscribed feeds; has <link rel="alternate">.
	_, cBase := site(t, func(base string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				fmt.Fprintf(w, `<html><head><link rel="alternate" type="application/rss+xml" href="/rss.xml"></head><body></body></html>`)
			case "/rss.xml":
				var items []string
				for i := range 10 {
					items = append(items, rssItem(fmt.Sprintf("Rust compiler internals %d", i), fmt.Sprintf("%s/p/%d", base, i),
						"rust borrow checker compiler", now.Add(-time.Duration(i)*24*time.Hour)))
				}
				fmt.Fprint(w, rssDoc("C Blog", base+"/", items...))
			default:
				http.NotFound(w, r)
			}
		}
	})
	// D: listed in A's OPML blogroll.
	_, dBase := site(t, func(base string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/feed.xml" {
				fmt.Fprint(w, rssDoc("D Blog", base+"/", rssItem("Gardening", base+"/g", "tomatoes", now.Add(-48*time.Hour))))
				return
			}
			http.NotFound(w, r)
		}
	})
	// S: stale feed linked from two feeds; dropped (newest entry > 30 days).
	_, sBase := site(t, func(base string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/feed" {
				fmt.Fprint(w, rssDoc("Stale", base+"/", rssItem("Old", base+"/o", "rust", now.AddDate(0, 0, -60))))
				return
			}
			if r.URL.Path == "/" {
				fmt.Fprint(w, "<html><head></head><body>no link</body></html>")
				return
			}
			http.NotFound(w, r)
		}
	})
	// F: found through Hacker News; feed at the fallback path /index.xml.
	_, fBase := site(t, func(base string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				fmt.Fprint(w, "<html><head></head><body>hi</body></html>")
			case "/index.xml":
				fmt.Fprint(w, rssDoc("F Blog", base+"/", rssItem("Rust async", base+"/a", "rust tokio", now.Add(-time.Hour))))
			default:
				http.NotFound(w, r)
			}
		}
	})
	// HN, Mastodon and Hatena stand-ins.
	var hnQueries, mastodonPaths, hatenaPaths []string
	_, hnBase := site(t, func(string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			hnQueries = append(hnQueries, r.URL.Query().Get("query"))
			if r.URL.Query().Get("tags") != "story" || r.URL.Query().Get("hitsPerPage") != "20" {
				t.Errorf("unexpected HN query %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"hits": []map[string]any{{"url": fBase + "/post"}, {"url": nil}}})
		}
	})
	_, mBase := site(t, func(base string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mastodonPaths = append(mastodonPaths, r.URL.Path)
			desc := fmt.Sprintf(`&lt;a href="%s/@someone"&gt;me&lt;/a&gt; &lt;a href="%s/x"&gt;c&lt;/a&gt;`, base, cBase)
			fmt.Fprint(w, rssDoc("tag", base, rssItem("toot", base+"/@u/1", desc, now)))
		}
	})
	_, hatenaBase := site(t, func(string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			hatenaPaths = append(hatenaPaths, r.URL.EscapedPath()+"?"+r.URL.RawQuery)
			fmt.Fprint(w, rssDoc("hatena", "https://b.hatena.ne.jp/", rssItem("bm", cBase+"/p/1", "", now), rssItem("self", "https://b.hatena.ne.jp/entry/1", "", now)))
		}
	})
	// A and B: subscribed sites. A publishes an OPML blogroll listing D.
	_, aBase := site(t, func(base string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				fmt.Fprint(w, `<html><head><link rel="blogroll" type="text/x-opml" href="/br.opml"></head><body></body></html>`)
			case "/br.opml":
				fmt.Fprintf(w, `<?xml version="1.0"?><opml version="2.0"><body><outline text="D" xmlUrl="%s/feed.xml" htmlUrl="%s/"/></body></opml>`, dBase, dBase)
			default:
				http.NotFound(w, r)
			}
		}
	})
	_, bBase := site(t, func(string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }
	})

	// User and subscriptions.
	hash, _ := auth.HashPassword("discovery-password")
	user, err := q.CreateUser(ctx, db.CreateUserParams{Email: "d@example.com", PasswordHash: hash})
	if err != nil {
		t.Fatal(err)
	}
	inst := hostOf(mBase)
	t1, t2 := true, true
	if _, err := q.UpdateUserSettings(ctx, db.UpdateUserSettingsParams{ID: user.ID, ExternalSearchEnabled: &t1, DiscoveryEnabled: &t2, SetMastodonInstance: true, MastodonInstance: &inst}); err != nil {
		t.Fatal(err)
	}
	var feedIDs []uuid.UUID
	for _, b := range []string{aBase, bBase} {
		site := b + "/"
		f, err := q.InsertFeed(ctx, db.InsertFeedParams{Url: b + "/feed.xml", Title: "Feed " + b, SiteUrl: &site})
		if err != nil {
			t.Fatal(err)
		}
		feedIDs = append(feedIDs, f.ID)
		if _, err := q.CreateSubscription(ctx, db.CreateSubscriptionParams{UserID: user.ID, FeedID: f.ID}); err != nil {
			t.Fatal(err)
		}
		for i := range 3 {
			html := fmt.Sprintf(`<p>Rust and the borrow checker <a href="%s/post/%d">C</a> <a href="%s/old">S</a> <a href="https://twitter.com/x">t</a></p>`, cBase, i, sBase)
			summary := "Rust borrow checker compiler notes"
			if _, err := q.UpsertEntry(ctx, db.UpsertEntryParams{
				FeedID: f.ID, Guid: fmt.Sprintf("%s-%d", b, i), Url: fmt.Sprintf("%s/e/%d", b, i), Title: "Rust compiler internals",
				ContentHtml: &html, Summary: &summary, PublishedAt: now.Add(-time.Duration(i) * time.Hour),
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Unrelated corpus documents for IDF.
	other, _ := q.InsertFeed(ctx, db.InsertFeedParams{Url: "https://other.example/feed", Title: "Other"})
	for i := range 20 {
		s := "cooking recipes and gardening"
		if _, err := q.UpsertEntry(ctx, db.UpsertEntryParams{FeedID: other.ID, Guid: fmt.Sprint(i), Title: "Cooking pasta", Summary: &s, PublishedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	// A pinned and an excluded interest.
	if _, err := q.UpsertInterestTermMode(ctx, db.UpsertInterestTermModeParams{UserID: user.ID, Term: "tokio", Mode: "pinned"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertInterestTermMode(ctx, db.UpsertInterestTermModeParams{UserID: user.ID, Term: "notes", Mode: "excluded"}); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	client := safehttp.New(safehttp.Options{Version: "test", AllowPrivateNetworks: true, Timeout: 5 * time.Second})
	tok, err := DefaultTokenizer()
	if err != nil {
		t.Fatal(err)
	}
	keyer := NewSiteKeyer(nil, nil)
	r := &Runner{
		Pool: pool, Client: client, Keyer: keyer, Tokenizer: tok, Sanitizer: feed.NewSanitizer(), Logger: logger,
		External: &External{
			Client: client, Keyer: keyer, Logger: logger, Budget: &Budget{Load: LoadExternalCalls(pool)},
			Limits: Limits{HN: 50, Mastodon: 25, Hatena: 25}, HNBase: hnBase, HatenaBase: hatenaBase, MastodonScheme: "http",
		},
	}

	run, err := q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{UserID: user.ID, Trigger: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	r.Tick(ctx)

	var status string
	var errMsg *string
	var calls []byte
	var queries []string
	if err := pool.QueryRow(ctx, `SELECT status, error, external_calls, queries FROM discovery_runs WHERE id = $1`, run.ID).Scan(&status, &errMsg, &calls, &queries); err != nil {
		t.Fatal(err)
	}
	if status != "succeeded" {
		t.Fatalf("run status = %s (%v)", status, errMsg)
	}
	if queries[0] != "tokio" || slices.Contains(queries, "notes") || !slices.Contains(queries, "rust") {
		t.Errorf("queries = %v", queries)
	}
	var callMap map[string]int
	_ = json.Unmarshal(calls, &callMap)
	if callMap["hn"] == 0 || callMap["hatena"] == 0 || callMap["mastodon:"+inst] == 0 {
		t.Errorf("external calls = %v", callMap)
	}
	if len(hnQueries) == 0 || len(mastodonPaths) == 0 || !strings.HasPrefix(mastodonPaths[0], "/tags/") || !strings.HasSuffix(hatenaPaths[0], "?mode=rss") {
		t.Errorf("external requests: hn=%v mastodon=%v hatena=%v", hnQueries, mastodonPaths, hatenaPaths)
	}

	// Interest terms.
	terms, _ := q.ListInterestTerms(ctx, user.ID)
	var auto []string
	for _, it := range terms {
		if it.Mode == "auto" {
			auto = append(auto, it.Term)
		}
	}
	if !slices.Contains(auto, "rust") || slices.Contains(auto, "notes") {
		t.Errorf("auto terms = %v", auto)
	}

	// Candidates.
	cands, err := q.ListCandidates(ctx, db.ListCandidatesParams{UserID: user.ID, Status: "new"})
	if err != nil {
		t.Fatal(err)
	}
	byURL := map[string]db.FeedCandidate{}
	for _, c := range cands {
		byURL[c.FeedUrl] = c
	}
	c, ok := byURL[cBase+"/rss.xml"]
	if !ok {
		t.Fatalf("C missing; candidates = %v", keysOf(byURL))
	}
	if !slices.Contains(c.Sources, "link") || !slices.Contains(c.Sources, "hatena") || !slices.Contains(c.Sources, "mastodon") ||
		len(c.LinkedByFeedIds) != 2 || !slices.Contains(c.MatchedTerms, "rust") || c.Title != "C Blog" || c.Score <= 0.5 {
		t.Errorf("C = %+v", c)
	}
	var samples []map[string]any
	_ = json.Unmarshal(c.SampleEntries, &samples)
	if len(samples) != 3 {
		t.Errorf("samples = %v", samples)
	}
	d, ok := byURL[dBase+"/feed.xml"]
	if !ok || !slices.Equal(d.Sources, []string{"blogroll"}) || len(d.LinkedByFeedIds) != 1 || d.LinkedByFeedIds[0] != feedIDs[0] {
		t.Errorf("D = %+v (ok=%v)", d, ok)
	}
	f, ok := byURL[fBase+"/index.xml"]
	if !ok || !slices.Equal(f.Sources, []string{"hn"}) {
		t.Errorf("F = %+v (ok=%v)", f, ok)
	}
	if _, ok := byURL[sBase+"/feed"]; ok {
		t.Error("stale feed proposed")
	}
	if c.Score <= f.Score {
		t.Errorf("C (%v) should outrank F (%v)", c.Score, f.Score)
	}
	// Caches: site feed detection and blogroll.
	var cached int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM site_feed_cache`).Scan(&cached)
	var blog int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM feed_blogrolls WHERE is_feed`).Scan(&blog)
	if cached == 0 || blog != 1 {
		t.Errorf("site_feed_cache=%d feed_blogrolls=%d", cached, blog)
	}

	// Dismissed candidates are not proposed again; others are updated.
	if _, err := q.SetCandidateStatus(ctx, db.SetCandidateStatusParams{ID: f.ID, UserID: user.ID, Status: "dismissed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{UserID: user.ID, Trigger: "manual"}); err != nil {
		t.Fatal(err)
	}
	r.Tick(ctx)
	got, _ := q.GetCandidate(ctx, db.GetCandidateParams{ID: f.ID, UserID: user.ID})
	if got.Status != "dismissed" {
		t.Errorf("dismissed candidate status = %s", got.Status)
	}

	// Disabled users' manual runs fail; schedules skip them.
	f2 := false
	if _, err := q.UpdateUserSettings(ctx, db.UpdateUserSettingsParams{ID: user.ID, DiscoveryEnabled: &f2}); err != nil {
		t.Fatal(err)
	}
	run3, _ := q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{UserID: user.ID, Trigger: "manual"})
	r.Tick(ctx)
	_ = pool.QueryRow(ctx, `SELECT status FROM discovery_runs WHERE id = $1`, run3.ID).Scan(&status)
	if status != "failed" {
		t.Errorf("disabled run status = %s", status)
	}
}

func keysOf(m map[string]db.FeedCandidate) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestScheduledRuns(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := db.New(pool)
	hash, _ := auth.HashPassword("schedule-password")
	u, _ := q.CreateUser(ctx, db.CreateUserParams{Email: "s@example.com", PasswordHash: hash})
	off := false
	u2, _ := q.CreateUser(ctx, db.CreateUserParams{Email: "s2@example.com", PasswordHash: hash})
	_, _ = q.UpdateUserSettings(ctx, db.UpdateUserSettingsParams{ID: u2.ID, DiscoveryEnabled: &off})

	// 2026-12-13 03:59 JST: nothing due yet.
	now := time.Date(2026, 12, 12, 18, 59, 0, 0, time.UTC)
	r := &Runner{Pool: pool, Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return now }}
	if err := r.enqueueScheduled(ctx); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM discovery_runs WHERE trigger = 'schedule'`).Scan(&n)
		return n
	}
	if count() != 0 {
		t.Fatal("run enqueued before 04:00 JST")
	}
	// 04:30 JST: due (offset < 30 min), once.
	now = time.Date(2026, 12, 12, 19, 30, 0, 0, time.UTC)
	_ = r.enqueueScheduled(ctx)
	_ = r.enqueueScheduled(ctx)
	if count() != 1 {
		t.Fatalf("scheduled runs = %d, want 1", count())
	}
	var uid uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT user_id FROM discovery_runs`).Scan(&uid)
	if uid != u.ID {
		t.Fatal("run for disabled user")
	}
}

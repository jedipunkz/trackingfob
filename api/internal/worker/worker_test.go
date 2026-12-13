package worker

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
	"github.com/jedipunkz/trackingfob/api/internal/testdb"
)

func TestFetchLifecycle(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := db.New(pool)
	now := time.Now().UTC()

	var hits, notModified atomic.Int32
	fail := atomic.Bool{}
	mux := http.NewServeMux()
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		if r.Header.Get("If-None-Match") == `"v1"` {
			notModified.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		fmt.Fprintf(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>W</title><link>https://w.example/</link><ttl>60</ttl>
<item><title>New</title><guid>n1</guid><pubDate>%s</pubDate><description>&lt;img src=x onerror=alert(1)&gt;hi</description></item>
<item><title>Ancient</title><guid>old</guid><pubDate>%s</pubDate></item>
<item><title>No guid</title><link>https://w.example/ng</link><pubDate>%s</pubDate></item>
</channel></rss>`, now.Format(time.RFC1123Z), now.AddDate(-1, 0, 0).Format(time.RFC1123Z), now.Add(-time.Hour).Format(time.RFC1123Z))
	})
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/feed", http.StatusMovedPermanently)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	logger := slog.New(slog.DiscardHandler)
	fs := &feed.Service{
		Client: safehttp.New(safehttp.Options{Version: "test", AllowPrivateNetworks: true}), Pool: pool,
		Sanitizer: feed.NewSanitizer(), RetentionDays: 180, Logger: logger,
	}
	hash, _ := auth.HashPassword("worker-password")
	u, _ := q.CreateUser(ctx, db.CreateUserParams{Email: "w@example.com", PasswordHash: hash})
	f, err := q.InsertFeed(ctx, db.InsertFeedParams{Url: srv.URL + "/moved", Title: ""})
	if err != nil {
		t.Fatal(err)
	}
	orphan, _ := q.InsertFeed(ctx, db.InsertFeedParams{Url: srv.URL + "/orphan", Title: ""})

	// Feeds without subscribers are never claimed.
	claimed, err := q.ClaimDueFeeds(ctx, db.ClaimDueFeedsParams{LeaseSeconds: 600, Lim: 10})
	if err != nil || len(claimed) != 0 {
		t.Fatalf("claimed %d feeds without subscribers (%v)", len(claimed), err)
	}
	if _, err := q.CreateSubscription(ctx, db.CreateSubscriptionParams{UserID: u.ID, FeedID: f.ID}); err != nil {
		t.Fatal(err)
	}

	// The scheduler claims and fetches the due feed.
	sched := &Scheduler{Pool: pool, Feeds: fs, Concurrency: 4, PerHost: 2, Poll: 50 * time.Millisecond, Logger: logger}
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { sched.Run(rctx); close(done) }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, _ := q.GetFeed(ctx, f.ID)
		if got.LastFetchedAt != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("feed not fetched by the scheduler")
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	<-done

	got, _ := q.GetFeed(ctx, f.ID)
	if got.Url != srv.URL+"/feed" {
		t.Errorf("301 not applied: url = %s", got.Url)
	}
	if got.Etag == nil || *got.Etag != `"v1"` || got.Title != "W" || got.SiteUrl == nil || *got.SiteUrl != "https://w.example/" {
		t.Errorf("feed = %+v", got)
	}
	// The year-old item makes the average gap exceed the 6 hour cap.
	if got.FetchIntervalSec != 6*3600 {
		t.Errorf("interval = %d, want %d", got.FetchIntervalSec, 6*3600)
	}
	if o, _ := q.GetFeed(ctx, orphan.ID); o.LastFetchedAt != nil {
		t.Error("orphan feed fetched")
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM entries WHERE feed_id = $1`, f.ID).Scan(&n)
	if n != 2 {
		t.Errorf("entries = %d, want 2 (ancient item skipped)", n)
	}
	var content string
	_ = pool.QueryRow(ctx, `SELECT content_html FROM entries WHERE guid = 'n1'`).Scan(&content)
	if content == "" || containsAny(content, "onerror", "alert") {
		t.Errorf("content not sanitized: %q", content)
	}
	var ngGUID string
	_ = pool.QueryRow(ctx, `SELECT guid FROM entries WHERE title = 'No guid'`).Scan(&ngGUID)
	if ngGUID != "https://w.example/ng" {
		t.Errorf("guid fallback = %q", ngGUID)
	}

	// Conditional GET: 304 keeps entries and reschedules.
	got, _ = q.GetFeed(ctx, f.ID)
	if err := fs.Refresh(ctx, got); err != nil {
		t.Fatal(err)
	}
	if notModified.Load() != 1 {
		t.Errorf("If-None-Match not sent (304 count %d)", notModified.Load())
	}

	// Errors increase error_count with exponential backoff.
	fail.Store(true)
	got, _ = q.GetFeed(ctx, f.ID)
	_ = fs.Refresh(ctx, got)
	got, _ = q.GetFeed(ctx, f.ID)
	if got.ErrorCount != 1 || got.LastError == nil || time.Until(got.NextFetchAt) < 29*time.Minute {
		t.Errorf("after 1st error: %+v", got)
	}
	_ = fs.Refresh(ctx, got)
	got, _ = q.GetFeed(ctx, f.ID)
	if got.ErrorCount != 2 || time.Until(got.NextFetchAt) < 59*time.Minute {
		t.Errorf("after 2nd error: count=%d next in %v", got.ErrorCount, time.Until(got.NextFetchAt))
	}
	fail.Store(false)
	got.Etag = nil
	if err := fs.Refresh(ctx, got); err != nil {
		t.Fatal(err)
	}
	got, _ = q.GetFeed(ctx, f.ID)
	if got.ErrorCount != 0 || got.LastError != nil {
		t.Errorf("error not cleared: %+v", got)
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}

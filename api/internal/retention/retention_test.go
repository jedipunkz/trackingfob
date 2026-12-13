package retention

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/testdb"
)

func TestRetention(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := db.New(pool)
	now := time.Now()
	hash, _ := auth.HashPassword("retention-password")
	u, _ := q.CreateUser(ctx, db.CreateUserParams{Email: "r@example.com", PasswordHash: hash})
	f, _ := q.InsertFeed(ctx, db.InsertFeedParams{Url: "https://r.example/feed"})
	insert := func(guid string, published time.Time) int64 {
		if _, err := q.UpsertEntry(ctx, db.UpsertEntryParams{FeedID: f.ID, Guid: guid, Title: guid, PublishedAt: published}); err != nil {
			t.Fatal(err)
		}
		var id int64
		_ = pool.QueryRow(ctx, `SELECT id FROM entries WHERE guid = $1`, guid).Scan(&id)
		return id
	}
	_ = insert("old", now.AddDate(0, 0, -200))
	oldStarred := insert("old-starred", now.AddDate(0, 0, -300))
	for i := range 8 {
		insert(fmt.Sprintf("recent-%d", i), now.Add(-time.Duration(i)*time.Hour))
	}
	oldestRecentStarred := insert("recent-starred", now.Add(-100*time.Hour))
	if _, err := q.CreateSubscription(ctx, db.CreateSubscriptionParams{UserID: u.ID, FeedID: f.ID}); err != nil {
		t.Fatal(err)
	}
	yes := true
	for _, id := range []int64{oldStarred, oldestRecentStarred} {
		if _, err := q.UpsertEntryState(ctx, db.UpsertEntryStateParams{UserID: u.ID, EntryID: id, IsStarred: &yes}); err != nil {
			t.Fatal(err)
		}
	}
	// An expired refresh token is purged.
	if _, err := q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{UserID: u.ID, FamilyID: u.ID, TokenHash: []byte("x"), ExpiresAt: now.AddDate(0, 0, -2)}); err != nil {
		t.Fatal(err)
	}

	b := &Batch{Pool: pool, Days: 180, MaxPerFeed: 5, Logger: slog.New(slog.DiscardHandler)}
	res, err := b.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Old != 1 || res.Excess != 3 || res.RefreshTokens != 1 {
		t.Errorf("result = %+v", res)
	}
	rows, _ := pool.Query(ctx, `SELECT guid FROM entries ORDER BY published_at DESC`)
	var guids []string
	for rows.Next() {
		var g string
		_ = rows.Scan(&g)
		guids = append(guids, g)
	}
	want := []string{"recent-0", "recent-1", "recent-2", "recent-3", "recent-4", "recent-starred", "old-starred"}
	if fmt.Sprint(guids) != fmt.Sprint(want) {
		t.Errorf("remaining = %v, want %v", guids, want)
	}
}

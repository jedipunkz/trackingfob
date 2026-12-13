// Package retention deletes old entries (docs/design.md 4.3.1): entries older
// than RETENTION_DAYS and entries beyond the newest RETENTION_MAX_PER_FEED of
// each feed, except entries starred by anyone. It also purges expired
// refresh tokens.
package retention

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/jst"
)

// Batch runs the retention policy.
type Batch struct {
	Pool       *pgxpool.Pool
	Days       int
	MaxPerFeed int
	Logger     *slog.Logger
	Now        func() time.Time
}

func (b *Batch) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// Result counts deleted rows.
type Result struct {
	Old, Excess, RefreshTokens int64
}

// Run applies the policy once.
func (b *Batch) Run(ctx context.Context) (Result, error) {
	q := db.New(b.Pool)
	var res Result
	var err error
	cutoff := b.now().Add(-time.Duration(b.Days) * 24 * time.Hour)
	if res.Old, err = q.DeleteOldEntries(ctx, cutoff); err != nil {
		return res, err
	}
	if res.Excess, err = q.DeleteExcessEntries(ctx, int32(b.MaxPerFeed)); err != nil { //nolint:gosec // Validated positive config value.
		return res, err
	}
	if res.RefreshTokens, err = q.DeleteExpiredRefreshTokens(ctx); err != nil {
		return res, err
	}
	return res, nil
}

// Loop runs the batch every day at 03:00 JST until ctx is cancelled.
func (b *Batch) Loop(ctx context.Context) {
	for {
		next := jst.NextDaily(b.now(), 3, 0)
		t := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		start := time.Now()
		res, err := b.Run(ctx)
		if err != nil {
			b.Logger.ErrorContext(ctx, "retention batch failed", "err", err)
			continue
		}
		b.Logger.InfoContext(ctx, "retention batch finished", "deleted_old", res.Old, "deleted_excess", res.Excess,
			"deleted_refresh_tokens", res.RefreshTokens, "duration_ms", time.Since(start).Milliseconds())
	}
}

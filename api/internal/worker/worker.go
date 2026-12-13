// Package worker schedules feed fetches (docs/design.md 4.6): due feeds are
// leased with FOR UPDATE SKIP LOCKED and fetched with at most N concurrent
// requests in total and M per host.
package worker

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
)

// leaseDuration keeps a claimed feed away from other workers while it is
// fetched. If the worker dies, the feed becomes due again afterwards.
const leaseDuration = 10 * time.Minute

// perFetchTimeout bounds one fetch including storing the entries.
const perFetchTimeout = 2 * time.Minute

// Scheduler fetches due feeds.
type Scheduler struct {
	Pool        *pgxpool.Pool
	Feeds       *feed.Service
	Concurrency int
	PerHost     int
	Poll        time.Duration
	Logger      *slog.Logger

	mu    sync.Mutex
	hosts map[string]chan struct{}
}

func (s *Scheduler) hostSem(host string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hosts == nil {
		s.hosts = map[string]chan struct{}{}
	}
	c, ok := s.hosts[host]
	if !ok {
		c = make(chan struct{}, s.PerHost)
		s.hosts[host] = c
	}
	return c
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return strings.ToLower(u.Host)
}

// Run fetches feeds until ctx is cancelled, then waits for in-flight fetches.
func (s *Scheduler) Run(ctx context.Context) {
	slots := make(chan struct{}, s.Concurrency)
	wake := make(chan struct{}, 1)
	var wg sync.WaitGroup
	defer wg.Wait()
	t := time.NewTicker(s.Poll)
	defer t.Stop()
	// In-flight fetches finish on shutdown instead of being recorded as errors.
	workCtx := context.WithoutCancel(ctx)
	for {
		free := s.Concurrency - len(slots)
		claimed := 0
		if free > 0 {
			feeds, err := db.New(s.Pool).ClaimDueFeeds(ctx, db.ClaimDueFeedsParams{
				LeaseSeconds: int32(leaseDuration / time.Second),
				Lim:          int32(free), //nolint:gosec // Bounded by FETCH_CONCURRENCY.
			})
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				s.Logger.ErrorContext(ctx, "claim due feeds", "err", err)
			}
			claimed = len(feeds)
			for _, f := range feeds {
				slots <- struct{}{}
				wg.Add(1)
				go func(f db.Feed) {
					defer wg.Done()
					defer func() {
						<-slots
						select {
						case wake <- struct{}{}:
						default:
						}
					}()
					hs := s.hostSem(hostOf(f.Url))
					hs <- struct{}{}
					defer func() { <-hs }()
					fctx, cancel := context.WithTimeout(workCtx, perFetchTimeout)
					defer cancel()
					if err := s.Feeds.Refresh(fctx, f); err != nil {
						s.Logger.InfoContext(fctx, "feed fetch failed", "feed_id", f.ID, "err", err)
					}
				}(f)
			}
		}
		// Drain a backlog immediately; otherwise wait for a tick or a free slot.
		if claimed > 0 && claimed == free {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-wake:
			// Coalesce wake-ups with the poll interval to avoid hammering the DB.
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}
}

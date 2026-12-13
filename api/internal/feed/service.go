package feed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mmcdole/gofeed"

	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
)

// ErrNoFeedFound is returned when an HTML page links to no feed.
var ErrNoFeedFound = errors.New("no feed found at this URL")

// MultipleFeedsError is returned when an HTML page links to several feeds.
type MultipleFeedsError struct{ URLs []string }

func (e *MultipleFeedsError) Error() string {
	return fmt.Sprintf("multiple feeds found (%d)", len(e.URLs))
}

// FetchError is returned when the server answers with a non-200 status.
type FetchError struct{ Status int }

func (e *FetchError) Error() string { return fmt.Sprintf("HTTP %d", e.Status) }

// Service fetches and stores feeds. It is shared by the API server (initial
// fetch on subscribe) and the fetcher worker.
type Service struct {
	Client        *safehttp.Client
	Pool          *pgxpool.Pool
	Sanitizer     *Sanitizer
	RetentionDays int
	Logger        *slog.Logger
	Now           func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Cutoff returns the oldest publication time that is still ingested.
func (s *Service) Cutoff() time.Time {
	return s.now().Add(-time.Duration(s.RetentionDays) * 24 * time.Hour)
}

// Resolved is a fetched and parsed feed.
type Resolved struct {
	URL          string
	Feed         *gofeed.Feed
	Body         []byte
	ETag         string
	LastModified string
}

// Resolve fetches a user-supplied URL. A feed is returned as is; an HTML page
// is searched for <link rel="alternate"> feeds (docs/api.md 3.2).
func (s *Service) Resolve(ctx context.Context, rawURL string) (*Resolved, error) {
	u, err := NormalizeURL(rawURL)
	if err != nil {
		return nil, err
	}
	resp, err := s.Client.Get(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &FetchError{Status: resp.StatusCode}
	}
	if f, err := Parse(resp.Body); err == nil {
		feedURL := u
		if resp.PermanentURL != "" {
			if n, err := NormalizeURL(resp.PermanentURL); err == nil {
				feedURL = n
			}
		}
		return resolved(feedURL, f, resp), nil
	}
	links := DiscoverFeedLinks(resp.Body, resp.FinalURL)
	switch len(links) {
	case 0:
		return nil, ErrNoFeedFound
	case 1:
	default:
		return nil, &MultipleFeedsError{URLs: links}
	}
	feedURL, err := NormalizeURL(links[0])
	if err != nil {
		return nil, err
	}
	resp, err = s.Client.Get(ctx, feedURL, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &FetchError{Status: resp.StatusCode}
	}
	f, err := Parse(resp.Body)
	if err != nil {
		return nil, err
	}
	return resolved(feedURL, f, resp), nil
}

func resolved(u string, f *gofeed.Feed, resp *safehttp.Response) *Resolved {
	return &Resolved{
		URL:          u,
		Feed:         f,
		Body:         resp.Body,
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
	}
}

// Store saves the entries of a parsed feed and updates the feed's metadata
// and schedule. q should be bound to a transaction.
func (s *Service) Store(ctx context.Context, q *db.Queries, feedID uuid.UUID, r *Resolved) (int, error) {
	now := s.now()
	entries := s.Sanitizer.Items(r.Feed, r.URL, now, s.Cutoff())
	changed := 0
	for _, e := range entries {
		n, err := q.UpsertEntry(ctx, db.UpsertEntryParams{
			FeedID:      feedID,
			Guid:        e.GUID,
			Url:         e.URL,
			Title:       e.Title,
			Author:      e.Author,
			ContentHtml: e.ContentHTML,
			Summary:     e.Summary,
			PublishedAt: e.PublishedAt,
		})
		if err != nil {
			return changed, fmt.Errorf("upsert entry: %w", err)
		}
		changed += int(n)
	}
	interval := Interval(r.Feed, RSSTTL(r.Body, r.Feed))
	var siteURL *string
	if r.Feed.Link != "" {
		if u, err := resolve(r.URL, strings.TrimSpace(r.Feed.Link)); err == nil {
			siteURL = &u
		}
	}
	err := q.UpdateFeedFetched(ctx, db.UpdateFeedFetchedParams{
		ID:               feedID,
		Title:            truncateRunes(s.Sanitizer.PlainText(r.Feed.Title), 500),
		SiteUrl:          siteURL,
		Etag:             nonEmpty(r.ETag),
		LastModified:     nonEmpty(r.LastModified),
		FetchIntervalSec: int32(interval / time.Second), //nolint:gosec // At most 6 hours.
		NextFetchAt:      now.Add(interval),
	})
	if err != nil {
		return changed, fmt.Errorf("update feed: %w", err)
	}
	return changed, nil
}

// Refresh performs one scheduled fetch of a feed: conditional GET, parse,
// store, reschedule. Errors are recorded on the feed with exponential backoff.
func (s *Service) Refresh(ctx context.Context, f db.Feed) error {
	h := http.Header{}
	if f.Etag != nil && *f.Etag != "" {
		h.Set("If-None-Match", *f.Etag)
	}
	if f.LastModified != nil && *f.LastModified != "" {
		h.Set("If-Modified-Since", *f.LastModified)
	}
	q := db.New(s.Pool)
	resp, err := s.Client.Get(ctx, f.Url, h)
	if err != nil {
		return s.recordError(ctx, q, f, err)
	}
	if resp.StatusCode == http.StatusNotModified {
		return q.UpdateFeedNotModified(ctx, db.UpdateFeedNotModifiedParams{
			ID:          f.ID,
			NextFetchAt: s.now().Add(time.Duration(f.FetchIntervalSec) * time.Second),
		})
	}
	if resp.StatusCode != http.StatusOK {
		return s.recordError(ctx, q, f, &FetchError{Status: resp.StatusCode})
	}
	parsed, err := Parse(resp.Body)
	if err != nil {
		return s.recordError(ctx, q, f, ErrNotFeed)
	}
	feedURL := f.Url
	if resp.PermanentURL != "" {
		if n, err := NormalizeURL(resp.PermanentURL); err == nil && n != f.Url {
			updated, err := q.UpdateFeedURL(ctx, db.UpdateFeedURLParams{ID: f.ID, NewUrl: n})
			if err != nil {
				return s.recordError(ctx, q, f, err)
			}
			if updated > 0 {
				s.Logger.InfoContext(ctx, "feed moved permanently", "feed_id", f.ID, "url", n)
				feedURL = n
			}
		}
	}
	r := resolved(feedURL, parsed, resp)
	var changed int
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		changed, err = s.Store(ctx, db.New(tx), f.ID, r)
		return err
	})
	if err != nil {
		return s.recordError(ctx, q, f, err)
	}
	s.Logger.DebugContext(ctx, "feed fetched", "feed_id", f.ID, "changed", changed)
	return nil
}

func (s *Service) recordError(ctx context.Context, q *db.Queries, f db.Feed, cause error) error {
	msg := cause.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	next := s.now().Add(Backoff(int(f.ErrorCount) + 1))
	if err := q.UpdateFeedError(ctx, db.UpdateFeedErrorParams{ID: f.ID, LastError: &msg, NextFetchAt: next}); err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

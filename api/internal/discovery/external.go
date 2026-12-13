package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/jst"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
)

// External source names, also used in feed_candidates.sources.
const (
	SourceHN       = "hn"
	SourceMastodon = "mastodon"
	SourceHatena   = "hatena"
)

// Pacing between calls to the same source (docs/design.md 4.7.5). Variables
// so that tests can shorten them.
var (
	hnInterval       = time.Second
	mastodonInterval = 2 * time.Second
	hatenaInterval   = 2 * time.Second
)

// Limits are the daily call limits shared by all users.
type Limits struct {
	HN       int
	Mastodon int // per instance
	Hatena   int
}

var (
	errBudgetExhausted = errors.New("daily limit reached")
	errSourceStopped   = errors.New("source stopped for today after an error")
)

// Budget tracks external calls per JST day across all users and paces them.
// Keys are "hn", "hatena" and "mastodon:<instance>".
type Budget struct {
	mu      sync.Mutex
	day     time.Time
	used    map[string]int
	stopped map[string]bool
	last    map[string]time.Time
	// Load returns the calls already made since the start of the day (from
	// discovery_runs), so that restarts do not reset the limits.
	Load func(ctx context.Context, since time.Time) (map[string]int, error)
	Now  func() time.Time
}

func (b *Budget) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// rollover resets the counters at the start of a JST day.
func (b *Budget) rollover(ctx context.Context) error {
	day := jst.StartOfDay(b.now())
	if b.used != nil && b.day.Equal(day) {
		return nil
	}
	b.day = day
	b.used = map[string]int{}
	b.stopped = map[string]bool{}
	if b.last == nil {
		b.last = map[string]time.Time{}
	}
	if b.Load != nil {
		used, err := b.Load(ctx, day)
		if err != nil {
			b.used = nil
			return err
		}
		for k, v := range used {
			b.used[k] = v
		}
	}
	return nil
}

// Take reserves one call for key, waiting for the pacing interval.
func (b *Budget) Take(ctx context.Context, key string, limit int, interval time.Duration) error {
	b.mu.Lock()
	if err := b.rollover(ctx); err != nil {
		b.mu.Unlock()
		return err
	}
	if b.stopped[key] {
		b.mu.Unlock()
		return errSourceStopped
	}
	if b.used[key] >= limit {
		b.mu.Unlock()
		return errBudgetExhausted
	}
	b.used[key]++
	now := b.now()
	wait := b.last[key].Add(interval).Sub(now)
	if wait > 0 {
		now = now.Add(wait)
	}
	b.last[key] = now
	b.mu.Unlock()
	if wait > 0 {
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	return nil
}

// Stop disables key for the rest of the JST day.
func (b *Budget) Stop(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped != nil {
		b.stopped[key] = true
	}
}

// Used returns the calls made today for key.
func (b *Budget) Used(key string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.used[key]
}

// External queries the optional sources C (Hacker News), D (Mastodon tag RSS)
// and E (Hatena Bookmark search RSS). Only search terms are sent.
type External struct {
	Client     *safehttp.Client
	Keyer      *SiteKeyer
	Budget     *Budget
	Limits     Limits
	Logger     *slog.Logger
	HNBase     string // default https://hn.algolia.com
	HatenaBase string // default https://b.hatena.ne.jp
	// MastodonScheme is "https" in production; tests may use "http".
	MastodonScheme string
}

// SearchResult is the outcome of external searches for one run.
type SearchResult struct {
	Sites    Sites
	Calls    map[string]int
	Warnings []string
}

// IsASCIITerm reports whether a term consists of ASCII only (HN is English).
func IsASCIITerm(t string) bool {
	for _, r := range t {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return t != ""
}

// MastodonTag removes spaces and symbols from a term.
func MastodonTag(t string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			return r
		}
		return -1
	}, t)
}

func isStopStatus(code int) bool { return code == http.StatusTooManyRequests || code >= 500 }

// Search runs every enabled source for the terms. mastodonInstance may be "".
func (x *External) Search(ctx context.Context, terms []string, mastodonInstance string) SearchResult {
	res := SearchResult{Sites: Sites{}, Calls: map[string]int{}}
	for _, t := range terms {
		if IsASCIITerm(t) {
			x.hn(ctx, t, &res)
		}
	}
	if mastodonInstance != "" {
		for _, t := range terms {
			if tag := MastodonTag(t); tag != "" {
				x.mastodon(ctx, mastodonInstance, tag, &res)
			}
		}
	}
	for _, t := range terms {
		x.hatena(ctx, t, &res)
	}
	return res
}

func (x *External) get(ctx context.Context, key string, limit int, interval time.Duration, u string, res *SearchResult) (*safehttp.Response, bool) {
	if err := x.Budget.Take(ctx, key, limit, interval); err != nil {
		if !errors.Is(err, errBudgetExhausted) && !errors.Is(err, errSourceStopped) {
			x.Logger.WarnContext(ctx, "discovery: budget", "source", key, "err", err)
		}
		return nil, false
	}
	res.Calls[key]++
	r, err := x.Client.Get(ctx, u, http.Header{"Accept": {"*/*"}})
	if err != nil {
		x.Logger.WarnContext(ctx, "discovery: external request failed", "source", key, "err", err)
		return nil, false
	}
	if isStopStatus(r.StatusCode) {
		x.Budget.Stop(key)
		x.Logger.WarnContext(ctx, "discovery: external source stopped for today", "source", key, "status", r.StatusCode)
		return r, false
	}
	return r, r.StatusCode == http.StatusOK
}

func (x *External) add(res *SearchResult, source, link string, exclude func(*url.URL) bool) {
	u, err := url.Parse(link)
	if err != nil || exclude != nil && exclude(u) {
		return
	}
	key, ok := x.Keyer.Key(link)
	if !ok || x.Keyer.Excluded(key) {
		return
	}
	s := res.Sites.get(key)
	s.External[source]++
	if s.SampleURL == "" {
		s.SampleURL = link
	}
}

func (x *External) hn(ctx context.Context, term string, res *SearchResult) {
	base := x.HNBase
	if base == "" {
		base = "https://hn.algolia.com"
	}
	u := base + "/api/v1/search?" + url.Values{"query": {term}, "tags": {"story"}, "hitsPerPage": {"20"}}.Encode()
	r, ok := x.get(ctx, SourceHN, x.Limits.HN, hnInterval, u, res)
	if !ok {
		return
	}
	var body struct {
		Hits []struct {
			URL string `json:"url"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		x.Logger.WarnContext(ctx, "discovery: invalid HN response", "err", err)
		return
	}
	for _, h := range body.Hits {
		if h.URL != "" {
			x.add(res, SourceHN, h.URL, nil)
		}
	}
}

func (x *External) mastodon(ctx context.Context, instance, tag string, res *SearchResult) {
	scheme := x.MastodonScheme
	if scheme == "" {
		scheme = "https"
	}
	u := scheme + "://" + instance + "/tags/" + url.PathEscape(tag) + ".rss"
	key := SourceMastodon + ":" + instance
	r, ok := x.get(ctx, key, x.Limits.Mastodon, mastodonInterval, u, res)
	if r != nil && r.StatusCode == http.StatusNotFound {
		res.Warnings = append(res.Warnings, fmt.Sprintf("mastodon: %s does not provide tag RSS (HTTP 404)", instance))
		return
	}
	if !ok {
		return
	}
	f, err := feed.Parse(r.Body)
	if err != nil {
		return
	}
	exclude := func(u *url.URL) bool {
		return strings.EqualFold(u.Host, instance) || strings.HasPrefix(u.Path, "/@") || strings.HasPrefix(u.Path, "/tags/")
	}
	for _, it := range f.Items {
		for _, link := range feed.ExtractLinks(it.Description+" "+it.Content, it.Link) {
			x.add(res, SourceMastodon, link, exclude)
		}
	}
}

func (x *External) hatena(ctx context.Context, term string, res *SearchResult) {
	base := x.HatenaBase
	if base == "" {
		base = "https://b.hatena.ne.jp"
	}
	u := base + "/q/" + url.PathEscape(term) + "?mode=rss"
	r, ok := x.get(ctx, SourceHatena, x.Limits.Hatena, hatenaInterval, u, res)
	if !ok {
		return
	}
	f, err := feed.Parse(r.Body)
	if err != nil {
		return
	}
	exclude := func(u *url.URL) bool { return strings.EqualFold(u.Hostname(), "b.hatena.ne.jp") }
	for _, it := range f.Items {
		if it.Link != "" {
			x.add(res, SourceHatena, it.Link, exclude)
		}
	}
}

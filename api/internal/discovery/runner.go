package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mmcdole/gofeed"

	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/jst"
	"github.com/jedipunkz/trackingfob/api/internal/opml"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
)

// Tunables from docs/design.md 4.7.
const (
	lookback          = 30 * 24 * time.Hour
	interestTermCount = 30
	searchTermCount   = 5
	maxSitesToExamine = 50
	maxCandidates     = 20
	siteConcurrency   = 4
	siteCacheTTL      = 30 * 24 * time.Hour
	blogrollTTL       = 30 * 24 * time.Hour
	candidateEntries  = 20
	sampleEntryCount  = 3
	matchedTermCount  = 5
	maxUserEntries    = 5000
	maxCorpusEntries  = 20000
	corpusTTL         = 6 * time.Hour
	maxBlogrollLinks  = 300
	scheduleHour      = 4
	scheduleSpreadMin = 30
	pollInterval      = time.Minute
)

// fallbackFeedPaths are tried when a top page has no <link rel="alternate">.
var fallbackFeedPaths = []string{"feed", "rss", "rss.xml", "atom.xml", "index.xml"}

// Runner executes discovery runs.
type Runner struct {
	Pool      *pgxpool.Pool
	Client    *safehttp.Client
	Keyer     *SiteKeyer
	Tokenizer *Tokenizer
	External  *External
	Sanitizer *feed.Sanitizer
	Logger    *slog.Logger
	Now       func() time.Time

	corpusMu sync.Mutex
	corpus   *Corpus
	corpusAt time.Time
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) q() *db.Queries { return db.New(r.Pool) }

// Loop polls queued runs every minute and enqueues the daily scheduled runs
// (04:00 JST plus a per-user offset) until ctx is cancelled.
func (r *Runner) Loop(ctx context.Context) {
	if n, err := r.q().FailStaleDiscoveryRuns(ctx); err != nil {
		r.Logger.ErrorContext(ctx, "discovery: reset stale runs", "err", err)
	} else if n > 0 {
		r.Logger.WarnContext(ctx, "discovery: marked interrupted runs as failed", "count", n)
	}
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		r.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick enqueues due scheduled runs and executes every queued run.
func (r *Runner) Tick(ctx context.Context) {
	if err := r.enqueueScheduled(ctx); err != nil && ctx.Err() == nil {
		r.Logger.ErrorContext(ctx, "discovery: schedule", "err", err)
	}
	for ctx.Err() == nil {
		run, err := r.q().ClaimQueuedDiscoveryRun(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return
		}
		if err != nil {
			if ctx.Err() == nil {
				r.Logger.ErrorContext(ctx, "discovery: claim run", "err", err)
			}
			return
		}
		r.Execute(ctx, run)
	}
}

// UserOffset spreads scheduled runs over 30 minutes.
func UserOffset(id uuid.UUID) time.Duration {
	h := fnv.New32a()
	_, _ = h.Write(id[:])
	return time.Duration(h.Sum32()%scheduleSpreadMin) * time.Minute
}

func (r *Runner) enqueueScheduled(ctx context.Context) error {
	q := r.q()
	now := r.now()
	users, err := q.ListDiscoveryUsers(ctx)
	if err != nil {
		return err
	}
	for _, uid := range users {
		at := jst.At(now, scheduleHour, 0).Add(UserOffset(uid))
		if now.Before(at) {
			continue
		}
		exists, err := q.ScheduledRunExistsSince(ctx, db.ScheduledRunExistsSinceParams{UserID: uid, Since: at})
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := q.CreateDiscoveryRun(ctx, db.CreateDiscoveryRunParams{UserID: uid, Trigger: "schedule"}); err != nil {
			return err
		}
	}
	return nil
}

// runStats is recorded in discovery_runs.
type runStats struct {
	queries    []string
	calls      map[string]int
	sites      int
	candidates int
	warnings   []string
}

// Execute runs one claimed run and records its result.
func (r *Runner) Execute(ctx context.Context, run db.DiscoveryRun) {
	start := time.Now()
	st := &runStats{calls: map[string]int{}}
	err := r.run(ctx, run.UserID, st)
	status := "succeeded"
	var msg *string
	if err != nil {
		status = "failed"
		m := err.Error()
		if ctx.Err() != nil {
			m = "interrupted"
		}
		msg = &m
		r.Logger.ErrorContext(ctx, "discovery run failed", "run_id", run.ID, "user_id", run.UserID, "err", err)
	} else if len(st.warnings) > 0 {
		m := strings.Join(st.warnings, "; ")
		msg = &m
	}
	calls, _ := json.Marshal(st.calls)
	// Record the result even when ctx was cancelled during shutdown.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if ferr := r.q().FinishDiscoveryRun(fctx, db.FinishDiscoveryRunParams{
		ID: run.ID, Status: status, Queries: nonNil(st.queries), ExternalCalls: calls,
		SitesExamined: int32(st.sites), CandidatesFound: int32(st.candidates), Error: msg, //nolint:gosec // Small counts.
	}); ferr != nil {
		r.Logger.ErrorContext(ctx, "discovery: record run", "run_id", run.ID, "err", ferr)
	}
	r.Logger.InfoContext(ctx, "discovery run finished", "run_id", run.ID, "user_id", run.UserID, "trigger", run.Trigger,
		"status", status, "sites", st.sites, "candidates", st.candidates, "duration_ms", time.Since(start).Milliseconds())
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// LoadExternalCalls sums external_calls of runs started since a time. It is
// used as Budget.Load.
func LoadExternalCalls(pool *pgxpool.Pool) func(context.Context, time.Time) (map[string]int, error) {
	return func(ctx context.Context, since time.Time) (map[string]int, error) {
		rows, err := db.New(pool).ExternalCallsSince(ctx, &since)
		if err != nil {
			return nil, err
		}
		out := map[string]int{}
		for _, raw := range rows {
			var m map[string]int
			if json.Unmarshal(raw, &m) == nil {
				for k, v := range m {
					out[k] += v
				}
			}
		}
		return out, nil
	}
}

func (r *Runner) run(ctx context.Context, uid uuid.UUID, st *runStats) error {
	q := r.q()
	user, err := q.GetUserByID(ctx, uid)
	if err != nil {
		return fmt.Errorf("load user: %w", err)
	}
	if !user.DiscoveryEnabled {
		return errors.New("discovery is disabled for this user")
	}
	now := r.now()
	since := now.Add(-lookback)

	entries, err := q.ListUserRecentEntries(ctx, db.ListUserRecentEntriesParams{UserID: uid, Since: since, Lim: maxUserEntries})
	if err != nil {
		return fmt.Errorf("load entries: %w", err)
	}
	corpus, err := r.loadCorpus(ctx, since)
	if err != nil {
		return err
	}

	// 1. Interest terms.
	docs := make([]WeightedDoc, 0, len(entries))
	for _, e := range entries {
		text := e.Title
		if e.Summary != nil {
			text += "\n" + *e.Summary
		}
		docs = append(docs, WeightedDoc{Terms: r.Tokenizer.Terms(text), Weight: ArticleWeight(e.IsRead, e.IsStarred)})
	}
	top := TopTerms(TFIDF(docs, corpus), interestTermCount)
	if err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		tq := db.New(tx)
		if err := tq.DeleteAutoInterestTerms(ctx, uid); err != nil {
			return err
		}
		for _, t := range top {
			if err := tq.InsertAutoInterestTerm(ctx, db.InsertAutoInterestTermParams{UserID: uid, Term: t.Term, Weight: t.Score}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return fmt.Errorf("save interest terms: %w", err)
	}
	terms, err := q.ListInterestTerms(ctx, uid)
	if err != nil {
		return err
	}
	interests, queries := InterestVector(terms)
	st.queries = queries

	// 2. Sites.
	subs, err := q.ListUserFeedSites(ctx, uid)
	if err != nil {
		return err
	}
	excludedKeys := map[string]bool{}
	subscribedURLs := map[string]bool{}
	feedSites := map[uuid.UUID]map[string]bool{}
	for _, s := range subs {
		keys := map[string]bool{}
		for _, u := range []string{s.Url, deref(s.SiteUrl)} {
			if k, ok := r.Keyer.Key(u); ok {
				keys[k] = true
				excludedKeys[k] = true
			}
		}
		feedSites[s.FeedID] = keys
		subscribedURLs[s.Url] = true
	}
	articles := make([]Article, 0, len(entries))
	for _, e := range entries {
		html := deref(e.ContentHtml)
		if html == "" {
			continue
		}
		articles = append(articles, Article{FeedID: e.FeedID, URL: e.Url, HTML: html, Read: e.IsRead, Starred: e.IsStarred})
	}
	sites := LinkAnalysis(r.Keyer, articles, feedSites, excludedKeys)

	blog, err := r.blogrollSites(ctx, subs, feedSites)
	if err != nil {
		return err
	}
	sites.Merge(blog)

	if user.ExternalSearchEnabled && r.External != nil && len(queries) > 0 {
		res := r.External.Search(ctx, queries, deref(user.MastodonInstance))
		sites.Merge(res.Sites)
		st.calls = res.Calls
		st.warnings = append(st.warnings, res.Warnings...)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// 3. Exclusions.
	exclusions, err := q.ListCandidateExclusions(ctx, uid)
	if err != nil {
		return err
	}
	excludedURLs := map[string]bool{}
	for _, ex := range exclusions {
		if ex.SiteKey != "" {
			excludedKeys[ex.SiteKey] = true
		}
		excludedURLs[ex.FeedUrl] = true
	}
	for key := range sites {
		if excludedKeys[key] || r.Keyer.Excluded(key) {
			delete(sites, key)
		}
	}

	// 4-6. Detect, fetch and score feeds of the top sites.
	prioritized := sites.Prioritized(maxSitesToExamine)
	st.sites = len(prioritized)
	cands := r.examine(ctx, prioritized, interests, func(u string) bool { return subscribedURLs[u] || excludedURLs[u] })
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].feedURL < cands[j].feedURL
	})
	seen := map[string]bool{}
	for _, c := range cands {
		if st.candidates >= maxCandidates {
			break
		}
		if seen[c.feedURL] {
			continue
		}
		seen[c.feedURL] = true
		samples, _ := json.Marshal(c.samples)
		if err := q.UpsertCandidate(ctx, db.UpsertCandidateParams{
			UserID: uid, FeedUrl: c.feedURL, SiteUrl: c.siteURL, SiteKey: c.site.Key, Title: c.title,
			Description: c.description, Score: c.score, Sources: nonNil(c.site.Sources()),
			LinkedByFeedIds: c.linkedBy(), MatchedTerms: nonNil(c.matched), SampleEntries: samples,
		}); err != nil {
			return fmt.Errorf("save candidate: %w", err)
		}
		st.candidates++
	}
	return nil
}

// InterestVector builds the user's term vector (pinned and auto terms) and
// the external search terms: every pinned term, then auto terms by weight up
// to five in total. Excluded terms are never used.
func InterestVector(terms []db.InterestTerm) (map[string]float64, []string) {
	vec := map[string]float64{}
	var pinned, auto []db.InterestTerm
	for _, t := range terms {
		switch t.Mode {
		case "pinned":
			w := t.Weight
			if w <= 0 {
				w = 1
			}
			vec[t.Term] = w
			pinned = append(pinned, t)
		case "auto":
			vec[t.Term] = t.Weight
			auto = append(auto, t)
		}
	}
	sort.SliceStable(auto, func(i, j int) bool { return auto[i].Weight > auto[j].Weight })
	queries := make([]string, 0, searchTermCount)
	for _, t := range pinned {
		queries = append(queries, t.Term)
	}
	for _, t := range auto {
		if len(queries) >= searchTermCount {
			break
		}
		queries = append(queries, t.Term)
	}
	return vec, queries
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (r *Runner) loadCorpus(ctx context.Context, since time.Time) (*Corpus, error) {
	r.corpusMu.Lock()
	defer r.corpusMu.Unlock()
	if r.corpus != nil && time.Since(r.corpusAt) < corpusTTL {
		return r.corpus, nil
	}
	rows, err := r.q().ListRecentEntryTexts(ctx, db.ListRecentEntryTextsParams{Since: since, Lim: maxCorpusEntries})
	if err != nil {
		return nil, fmt.Errorf("load corpus: %w", err)
	}
	docs := make([][]string, 0, len(rows))
	for _, row := range rows {
		text := row.Title
		if row.Summary != nil {
			text += "\n" + *row.Summary
		}
		docs = append(docs, r.Tokenizer.Terms(text))
	}
	r.corpus = NewCorpus(docs)
	r.corpusAt = time.Now()
	return r.corpus, nil
}

// blogrollSites implements source B using feed_blogrolls (refreshed every 30 days).
func (r *Runner) blogrollSites(ctx context.Context, subs []db.ListUserFeedSitesRow, feedSites map[uuid.UUID]map[string]bool) (Sites, error) {
	q := r.q()
	ids := make([]uuid.UUID, 0, len(subs))
	for _, s := range subs {
		ids = append(ids, s.FeedID)
		if s.SiteUrl == nil || *s.SiteUrl == "" {
			continue
		}
		if s.BlogrollCheckedAt != nil && r.now().Sub(*s.BlogrollCheckedAt) < blogrollTTL {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		links := r.fetchBlogroll(ctx, *s.SiteUrl, feedSites[s.FeedID])
		err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
			tq := db.New(tx)
			if err := tq.DeleteBlogroll(ctx, s.FeedID); err != nil {
				return err
			}
			for _, l := range links {
				if err := tq.InsertBlogrollLink(ctx, db.InsertBlogrollLinkParams{FeedID: s.FeedID, SiteKey: l.key, Url: l.url, IsFeed: l.isFeed}); err != nil {
					return err
				}
			}
			return tq.SetFeedBlogrollChecked(ctx, s.FeedID)
		})
		if err != nil {
			return nil, fmt.Errorf("save blogroll: %w", err)
		}
	}
	rows, err := q.ListBlogrolls(ctx, ids)
	if err != nil {
		return nil, err
	}
	sites := Sites{}
	for _, row := range rows {
		if feedSites[row.FeedID][row.SiteKey] {
			continue
		}
		s := sites.get(row.SiteKey)
		s.BlogrollFeeds[row.FeedID] = true
		if row.IsFeed && s.FeedURL == "" {
			s.FeedURL = row.Url
		}
		if s.SampleURL == "" {
			s.SampleURL = row.Url
		}
	}
	return sites, nil
}

type blogrollLink struct {
	key, url string
	isFeed   bool
}

// fetchBlogroll looks for <link rel="blogroll"> (OPML), then /blogroll.opml,
// /blogroll and /links on the subscribed site.
func (r *Runner) fetchBlogroll(ctx context.Context, siteURL string, own map[string]bool) []blogrollLink {
	u, err := url.Parse(siteURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	root := u.Scheme + "://" + u.Host + "/"
	var tries []string
	if resp, err := r.Client.Get(ctx, siteURL, nil); err == nil && resp.StatusCode == http.StatusOK {
		tries = append(tries, feed.DiscoverRelLinks(resp.Body, resp.FinalURL, "blogroll")...)
	}
	tries = append(tries, root+"blogroll.opml", root+"blogroll", root+"links")
	for _, t := range tries {
		resp, err := r.Client.Get(ctx, t, nil)
		if err != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		if links := r.parseBlogroll(resp, own); len(links) > 0 {
			return links
		}
	}
	return nil
}

func (r *Runner) parseBlogroll(resp *safehttp.Response, own map[string]bool) []blogrollLink {
	seen := map[string]bool{}
	var out []blogrollLink
	add := func(key, u string, isFeed bool) {
		if key == "" || seen[key] || own[key] || r.Keyer.Excluded(key) || len(out) >= maxBlogrollLinks {
			return
		}
		seen[key] = true
		out = append(out, blogrollLink{key: key, url: u, isFeed: isFeed})
	}
	if bytes.Contains(resp.Body[:min(len(resp.Body), 4096)], []byte("<opml")) {
		items, err := opml.Parse(resp.Body)
		if err != nil {
			return nil
		}
		for _, it := range items {
			fu, err := feed.NormalizeURL(it.XMLURL)
			if err != nil {
				continue
			}
			src := it.HTMLURL
			if src == "" {
				src = fu
			}
			if key, ok := r.Keyer.Key(src); ok {
				add(key, fu, true)
			}
		}
		return out
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(ct, "html") {
		return nil
	}
	for _, link := range feed.ExtractLinks(string(resp.Body), resp.FinalURL) {
		if key, ok := r.Keyer.Key(link); ok {
			add(key, link, false)
		}
	}
	return out
}

// candidate is a scored feed.
type candidate struct {
	site        *Site
	feedURL     string
	siteURL     string
	title       string
	description *string
	score       float64
	matched     []string
	samples     []sampleEntry
}

type sampleEntry struct {
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	PublishedAt *time.Time `json:"published_at"`
}

func (c *candidate) linkedBy() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(c.site.LinkFeeds)+len(c.site.BlogrollFeeds))
	for id := range c.site.LinkFeeds {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	var extra []uuid.UUID
	for id := range c.site.BlogrollFeeds {
		if !c.site.LinkFeeds[id] {
			extra = append(extra, id)
		}
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i].String() < extra[j].String() })
	return append(ids, extra...)
}

// examine detects, fetches and scores the feeds of sites, four at a time.
func (r *Runner) examine(ctx context.Context, sites []*Site, interests map[string]float64, skip func(string) bool) []*candidate {
	var (
		mu  sync.Mutex
		out []*candidate
		wg  sync.WaitGroup
	)
	sem := make(chan struct{}, siteConcurrency)
	for _, s := range sites {
		select {
		case <-ctx.Done():
			wg.Wait()
			return out
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func(s *Site) {
			defer wg.Done()
			defer func() { <-sem }()
			c := r.examineSite(ctx, s, interests, skip)
			if c != nil {
				mu.Lock()
				out = append(out, c)
				mu.Unlock()
			}
		}(s)
	}
	wg.Wait()
	return out
}

func (r *Runner) examineSite(ctx context.Context, s *Site, interests map[string]float64, skip func(string) bool) *candidate {
	feedURL := s.FeedURL
	if feedURL == "" {
		feedURL = r.detectFeed(ctx, s.Key)
	}
	if feedURL == "" {
		return nil
	}
	if n, err := feed.NormalizeURL(feedURL); err == nil {
		feedURL = n
	}
	if skip(feedURL) {
		return nil
	}
	resp, err := r.Client.Get(ctx, feedURL, nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil
	}
	f, err := feed.Parse(resp.Body)
	if err != nil {
		return nil
	}
	return r.scoreFeed(s, feedURL, f, interests)
}

// scoreFeed applies docs/design.md 4.7.6. Feeds whose newest entry is older
// than 30 days (or undated) are dropped.
func (r *Runner) scoreFeed(s *Site, feedURL string, f *gofeed.Feed, interests map[string]float64) *candidate {
	now := r.now()
	type item struct {
		it *gofeed.Item
		t  time.Time
	}
	var items []item
	for _, it := range f.Items {
		if it == nil {
			continue
		}
		t := it.PublishedParsed
		if t == nil {
			t = it.UpdatedParsed
		}
		if t == nil {
			continue
		}
		items = append(items, item{it, *t})
	}
	if len(items) == 0 {
		return nil
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].t.After(items[j].t) })
	latest := items[0].t
	if now.Sub(latest) > lookback {
		return nil
	}
	recent := 0
	for _, it := range items {
		if now.Sub(it.t) <= lookback {
			recent++
		}
	}
	var docs []WeightedDoc
	for i, it := range items {
		if i >= candidateEntries {
			break
		}
		text := it.it.Title + "\n" + r.Sanitizer.PlainText(it.it.Description)
		docs = append(docs, WeightedDoc{Terms: r.Tokenizer.Terms(text), Weight: 1})
	}
	r.corpusMu.Lock()
	corpus := r.corpus
	r.corpusMu.Unlock()
	sim, matched := Cosine(interests, TFIDF(docs, corpus), matchedTermCount)

	c := &candidate{site: s, feedURL: feedURL, matched: matched}
	c.score = Score(sim, s.Mention(), Frequency(recent), Recency(latest, now))
	c.title = strings.TrimSpace(r.Sanitizer.PlainText(f.Title))
	if c.title == "" {
		c.title = s.Key
	}
	if d := r.Sanitizer.Summary(f.Description); d != "" {
		if rs := []rune(d); len(rs) > 300 {
			d = string(rs[:300]) + "…"
		}
		c.description = &d
	}
	c.siteURL = SiteURLs(s.Key)[0]
	if f.Link != "" {
		if u, err := url.Parse(f.Link); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			c.siteURL = u.String()
		}
	}
	for i, it := range items {
		if i >= sampleEntryCount {
			break
		}
		t := it.t.UTC()
		c.samples = append(c.samples, sampleEntry{Title: r.Sanitizer.PlainText(it.it.Title), URL: it.it.Link, PublishedAt: &t})
	}
	return c
}

// detectFeed finds the feed of a site: site_feed_cache (30 days), the top
// page's <link rel="alternate">, then common feed paths.
func (r *Runner) detectFeed(ctx context.Context, key string) string {
	q := r.q()
	cached, err := q.GetSiteFeedCache(ctx, db.GetSiteFeedCacheParams{SiteKey: key, FreshSince: r.now().Add(-siteCacheTTL)})
	if err == nil {
		return deref(cached.FeedUrl)
	}
	feedURL, title := r.detectUncached(ctx, key)
	if ctx.Err() != nil {
		return feedURL
	}
	var fu *string
	if feedURL != "" {
		fu = &feedURL
	}
	if err := q.UpsertSiteFeedCache(ctx, db.UpsertSiteFeedCacheParams{SiteKey: key, FeedUrl: fu, Title: title}); err != nil {
		r.Logger.WarnContext(ctx, "discovery: cache site feed", "err", err)
	}
	return feedURL
}

func (r *Runner) detectUncached(ctx context.Context, key string) (string, string) {
	for _, base := range SiteURLs(key) {
		resp, err := r.Client.Get(ctx, base, nil)
		if err != nil {
			if ctx.Err() != nil {
				return "", ""
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			continue
		}
		if f, err := feed.Parse(resp.Body); err == nil {
			return base, f.Title
		}
		if links := feed.DiscoverFeedLinks(resp.Body, resp.FinalURL); len(links) > 0 {
			return links[0], ""
		}
		for _, p := range fallbackFeedPaths {
			u := base + p
			fr, err := r.Client.Get(ctx, u, nil)
			if err != nil || fr.StatusCode != http.StatusOK {
				continue
			}
			if f, err := feed.Parse(fr.Body); err == nil {
				return u, f.Title
			}
		}
		// The site answered; do not retry over plain HTTP.
		return "", ""
	}
	return "", ""
}

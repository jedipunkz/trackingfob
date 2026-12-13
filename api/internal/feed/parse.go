package feed

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
)

// ErrNotFeed is returned when a document is not RSS, Atom or JSON Feed.
var ErrNotFeed = errors.New("document is not a feed")

// Parse parses RSS 0.9x/1.0/2.0, Atom or JSON Feed.
func Parse(body []byte) (*gofeed.Feed, error) {
	if gofeed.DetectFeedType(bytes.NewReader(body)) == gofeed.FeedTypeUnknown {
		return nil, ErrNotFeed
	}
	f, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil {
		return nil, errors.Join(ErrNotFeed, err)
	}
	return f, nil
}

var ttlRe = regexp.MustCompile(`(?is)<ttl>\s*(\d{1,6})\s*</ttl>`)

// RSSTTL returns the RSS <ttl> value, or 0.
func RSSTTL(body []byte, f *gofeed.Feed) time.Duration {
	if f == nil || f.FeedType != "rss" {
		return 0
	}
	m := ttlRe.FindSubmatch(body)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0
	}
	return time.Duration(n) * time.Minute
}

// Fetch intervals (docs/design.md 4.6).
const (
	MinInterval     = 15 * time.Minute
	MaxInterval     = 6 * time.Hour
	DefaultInterval = 30 * time.Minute
	MaxBackoff      = 24 * time.Hour
)

// Interval chooses the next fetch interval from the feed's ttl and the
// average gap between its newest entries, clamped to 15 minutes – 6 hours.
func Interval(f *gofeed.Feed, ttl time.Duration) time.Duration {
	d := DefaultInterval
	if f != nil {
		var times []time.Time
		for _, it := range f.Items {
			if t := itemTime(it); t != nil {
				times = append(times, *t)
			}
		}
		sort.Slice(times, func(i, j int) bool { return times[i].After(times[j]) })
		if len(times) > 10 {
			times = times[:10]
		}
		if len(times) >= 2 {
			gap := times[0].Sub(times[len(times)-1]) / time.Duration(len(times)-1)
			if gap > 0 {
				d = gap
			}
		}
	}
	if ttl > d {
		d = ttl
	}
	return min(max(d, MinInterval), MaxInterval)
}

// Backoff returns the retry delay after errorCount consecutive failures:
// 15 minutes doubled per failure, capped at 24 hours.
func Backoff(errorCount int) time.Duration {
	if errorCount < 1 {
		errorCount = 1
	}
	if errorCount > 10 {
		return MaxBackoff
	}
	return min(MinInterval*time.Duration(1<<errorCount), MaxBackoff)
}

func itemTime(it *gofeed.Item) *time.Time {
	if it.PublishedParsed != nil {
		return it.PublishedParsed
	}
	return it.UpdatedParsed
}

// Entry is a normalized, sanitized feed item ready to be stored.
type Entry struct {
	GUID        string
	URL         string
	Title       string
	Author      *string
	ContentHTML *string
	Summary     *string
	PublishedAt time.Time
}

// Items converts the feed items to entries. Items published before cutoff are
// dropped (docs/design.md 4.3.1). base is the feed URL.
func (s *Sanitizer) Items(f *gofeed.Feed, base string, now, cutoff time.Time) []Entry {
	linkBase := base
	if f.Link != "" {
		if u, err := resolve(base, f.Link); err == nil {
			linkBase = u
		}
	}
	seen := map[string]bool{}
	out := make([]Entry, 0, len(f.Items))
	for _, it := range f.Items {
		if it == nil {
			continue
		}
		e := Entry{Title: truncateRunes(s.PlainText(it.Title), 1000)}
		if it.Link != "" {
			if u, err := resolve(linkBase, strings.TrimSpace(it.Link)); err == nil {
				e.URL = u
			}
		}
		guid := strings.TrimSpace(it.GUID)
		if e.URL == "" && isHTTPURL(guid) {
			e.URL = guid
		}
		published := now
		if t := itemTime(it); t != nil {
			published = t.UTC()
		}
		if published.After(now.Add(24 * time.Hour)) {
			published = now
		}
		if published.Before(cutoff) {
			continue
		}
		e.PublishedAt = published
		switch {
		case guid != "":
			e.GUID = guid
		case e.URL != "":
			e.GUID = e.URL
		default:
			h := sha256.Sum256([]byte(e.Title + "|" + published.Format(time.RFC3339)))
			e.GUID = "sha256:" + hex.EncodeToString(h[:])
		}
		if len(e.GUID) > 2048 {
			h := sha256.Sum256([]byte(e.GUID))
			e.GUID = "sha256:" + hex.EncodeToString(h[:])
		}
		if seen[e.GUID] {
			continue
		}
		seen[e.GUID] = true
		if it.Author != nil && strings.TrimSpace(it.Author.Name) != "" {
			e.Author = ptr(strings.TrimSpace(it.Author.Name))
		} else if len(it.Authors) > 0 && it.Authors[0] != nil && strings.TrimSpace(it.Authors[0].Name) != "" {
			e.Author = ptr(strings.TrimSpace(it.Authors[0].Name))
		}
		raw := it.Content
		if strings.TrimSpace(raw) == "" {
			raw = it.Description
		}
		entryBase := e.URL
		if entryBase == "" {
			entryBase = linkBase
		}
		if c := s.Sanitize(raw, entryBase); c != "" {
			e.ContentHTML = &c
		}
		sumSrc := it.Description
		if strings.TrimSpace(sumSrc) == "" {
			sumSrc = it.Content
		}
		if sum := s.Summary(sumSrc); sum != "" {
			e.Summary = &sum
		}
		out = append(out, e)
	}
	return out
}

func resolve(base, ref string) (string, error) {
	b, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	r, err := url.Parse(ref)
	if err != nil {
		return "", err
	}
	u := b.ResolveReference(r)
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", ErrInvalidURL
	}
	return u.String(), nil
}

func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func ptr[T any](v T) *T { return &v }

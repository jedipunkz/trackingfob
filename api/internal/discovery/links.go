package discovery

import (
	"sort"

	"github.com/google/uuid"

	"github.com/jedipunkz/trackingfob/api/internal/feed"
)

// Article weights (docs/design.md 4.7.2, 4.7.4).
const (
	weightUnread  = 1.0
	weightRead    = 1.5
	weightStarred = 3.0
)

// ArticleWeight returns the weight of an entry by the user's state.
func ArticleWeight(read, starred bool) float64 {
	switch {
	case starred:
		return weightStarred
	case read:
		return weightRead
	default:
		return weightUnread
	}
}

// Article is an entry used for link analysis.
type Article struct {
	FeedID  uuid.UUID
	URL     string
	HTML    string
	Read    bool
	Starred bool
}

// Site aggregates mentions of one site key.
type Site struct {
	Key string
	// LinkFeeds are the subscribed feeds whose entries link to the site (A).
	LinkFeeds map[uuid.UUID]bool
	// WeightedLinks sums article weights of linking entries (A).
	WeightedLinks float64
	StarredLink   bool
	// BlogrollFeeds are the subscribed feeds whose blogroll lists the site (B).
	BlogrollFeeds map[uuid.UUID]bool
	// External counts appearances per external source (C/D/E).
	External map[string]int
	// FeedURL is known when the site came from an OPML blogroll.
	FeedURL string
	// SampleURL is a URL seen for the site.
	SampleURL string
}

func newSite(key string) *Site {
	return &Site{Key: key, LinkFeeds: map[uuid.UUID]bool{}, BlogrollFeeds: map[uuid.UUID]bool{}, External: map[string]int{}}
}

// Mention is min(1, (A feeds + B blogrolls + 0.5 x C/D/E appearances) / 3).
func (s *Site) Mention() float64 {
	ext := 0
	for _, n := range s.External {
		ext += n
	}
	return Mention(len(s.LinkFeeds), len(s.BlogrollFeeds), ext)
}

// Sources lists the candidate sources in API form.
func (s *Site) Sources() []string {
	var out []string
	if len(s.LinkFeeds) > 0 {
		out = append(out, "link")
	}
	if len(s.BlogrollFeeds) > 0 {
		out = append(out, "blogroll")
	}
	for _, src := range []string{SourceHN, SourceMastodon, SourceHatena} {
		if s.External[src] > 0 {
			out = append(out, src)
		}
	}
	return out
}

// Sites is a set of sites keyed by site key.
type Sites map[string]*Site

// get returns the site for key, creating it.
func (ss Sites) get(key string) *Site {
	s, ok := ss[key]
	if !ok {
		s = newSite(key)
		ss[key] = s
	}
	return s
}

// LinkAnalysis implements source A: count links from the user's articles to
// other sites. feedSites maps each subscribed feed to its own site keys;
// excluded holds keys that must be skipped (subscribed sites).
func LinkAnalysis(k *SiteKeyer, articles []Article, feedSites map[uuid.UUID]map[string]bool, excluded map[string]bool) Sites {
	all := Sites{}
	for _, a := range articles {
		w := ArticleWeight(a.Read, a.Starred)
		seen := map[string]bool{}
		for _, link := range feed.ExtractLinks(a.HTML, a.URL) {
			key, ok := k.Key(link)
			if !ok || seen[key] || excluded[key] || feedSites[a.FeedID][key] || k.Excluded(key) {
				continue
			}
			seen[key] = true
			s := all.get(key)
			s.LinkFeeds[a.FeedID] = true
			s.WeightedLinks += w
			if a.Starred {
				s.StarredLink = true
			}
			if s.SampleURL == "" {
				s.SampleURL = link
			}
		}
	}
	// Threshold: linked from two or more feeds, or from a starred entry.
	for key, s := range all {
		if len(s.LinkFeeds) < 2 && !s.StarredLink {
			delete(all, key)
		}
	}
	return all
}

// Merge adds the mentions of other into ss.
func (ss Sites) Merge(other Sites) {
	for key, o := range other {
		s := ss.get(key)
		for id := range o.LinkFeeds {
			s.LinkFeeds[id] = true
		}
		for id := range o.BlogrollFeeds {
			s.BlogrollFeeds[id] = true
		}
		for src, n := range o.External {
			s.External[src] += n
		}
		s.WeightedLinks += o.WeightedLinks
		s.StarredLink = s.StarredLink || o.StarredLink
		if s.FeedURL == "" {
			s.FeedURL = o.FeedURL
		}
		if s.SampleURL == "" {
			s.SampleURL = o.SampleURL
		}
	}
}

// Prioritized returns at most n sites ordered by mention, then weighted
// links, then key.
func (ss Sites) Prioritized(n int) []*Site {
	out := make([]*Site, 0, len(ss))
	for _, s := range ss {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		mi, mj := out[i].Mention(), out[j].Mention()
		if mi != mj {
			return mi > mj
		}
		if out[i].WeightedLinks != out[j].WeightedLinks {
			return out[i].WeightedLinks > out[j].WeightedLinks
		}
		return out[i].Key < out[j].Key
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

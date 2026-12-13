package discovery

import (
	"math"
	"sort"
	"time"
)

// Scoring weights (docs/design.md 4.7.6).
const (
	wSimilarity = 0.4
	wMention    = 0.3
	wFrequency  = 0.15
	wRecency    = 0.15
)

// Mention is min(1, (linkFeeds + blogrolls + 0.5 * external) / 3).
func Mention(linkFeeds, blogrolls, external int) float64 {
	return math.Min(1, (float64(linkFeeds)+float64(blogrolls)+0.5*float64(external))/3)
}

// Frequency is entries in the last 30 days / 30, capped at 1.0.
func Frequency(entriesLast30Days int) float64 {
	return math.Min(1, float64(entriesLast30Days)/30)
}

// Recency is 1.0 for an entry today, falling linearly to 0 at 30 days.
func Recency(latest, now time.Time) float64 {
	days := now.Sub(latest).Hours() / 24
	if days < 0 {
		days = 0
	}
	return math.Max(0, 1-days/30)
}

// Score combines the components.
func Score(similarity, mention, frequency, recency float64) float64 {
	return wSimilarity*similarity + wMention*mention + wFrequency*frequency + wRecency*recency
}

// Cosine returns the cosine similarity of two term vectors and the terms
// that contribute most to it (at most top).
func Cosine(a, b map[string]float64, top int) (float64, []string) {
	var dot, na, nb float64
	type contrib struct {
		term string
		v    float64
	}
	var cs []contrib
	for t, va := range a {
		na += va * va
		if vb, ok := b[t]; ok {
			dot += va * vb
			if va*vb > 0 {
				cs = append(cs, contrib{t, va * vb})
			}
		}
	}
	for _, vb := range b {
		nb += vb * vb
	}
	if na == 0 || nb == 0 {
		return 0, []string{}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].v != cs[j].v {
			return cs[i].v > cs[j].v
		}
		return cs[i].term < cs[j].term
	})
	terms := make([]string, 0, top)
	for i := 0; i < len(cs) && i < top; i++ {
		terms = append(terms, cs[i].term)
	}
	return math.Max(0, math.Min(1, dot/(math.Sqrt(na)*math.Sqrt(nb)))), terms
}

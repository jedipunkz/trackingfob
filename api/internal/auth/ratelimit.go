package auth

import (
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// IPLimiter is a per-key token bucket limiter (10 requests/minute per IP for
// /auth/*). Idle buckets are dropped to bound memory.
type IPLimiter struct {
	mu      sync.Mutex
	limit   rate.Limit
	burst   int
	buckets map[string]*bucket
	now     func() time.Time
	lastGC  time.Time
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

// NewIPLimiter allows n requests per period per key.
func NewIPLimiter(n int, period time.Duration) *IPLimiter {
	return &IPLimiter{
		limit:   rate.Every(period / time.Duration(n)),
		burst:   n,
		buckets: map[string]*bucket{},
		now:     time.Now,
	}
}

// Allow reports whether a request from key may proceed.
func (l *IPLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastGC) > 10*time.Minute {
		for k, b := range l.buckets {
			if now.Sub(b.seen) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastGC = now
	}
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{lim: rate.NewLimiter(l.limit, l.burst)}
		l.buckets[key] = b
	}
	b.seen = now
	return b.lim.AllowN(now, 1)
}

// ClientIP returns the client address. The rightmost X-Forwarded-For entry is
// used only when the TCP peer is a trusted proxy; otherwise the header is ignored
// so that clients cannot spoof their address to evade rate limits.
func ClientIP(remoteAddr, xff string, trusted []netip.Prefix) string {
	peer, err := netip.ParseAddrPort(remoteAddr)
	var peerAddr netip.Addr
	if err == nil {
		peerAddr = peer.Addr().Unmap()
	} else if a, err2 := netip.ParseAddr(remoteAddr); err2 == nil {
		peerAddr = a.Unmap()
	} else {
		return remoteAddr
	}
	if xff == "" || !inPrefixes(peerAddr, trusted) {
		return peerAddr.String()
	}
	parts := strings.Split(xff, ",")
	last := strings.TrimSpace(parts[len(parts)-1])
	if a, err := netip.ParseAddr(last); err == nil {
		return a.Unmap().String()
	}
	return peerAddr.String()
}

func inPrefixes(a netip.Addr, prefixes []netip.Prefix) bool {
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

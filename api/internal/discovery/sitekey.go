package discovery

import (
	"net"
	"net/url"
	"strings"
)

// DefaultPlatformHosts are hosts where many authors share one host name, so
// the site key includes the first path segment (docs/design.md 4.7.2).
var DefaultPlatformHosts = []string{
	"note.com", "zenn.dev", "qiita.com", "medium.com", "dev.to", "ameblo.jp", "speakerdeck.com", "sizu.me", "stand.fm",
}

// DefaultExcludedDomains are SNS, video, shopping, search, URL shorteners and
// generic services that are not useful recommendations. "name.*" matches the
// name under any public suffix (amazon.co.jp, google.com, ...).
var DefaultExcludedDomains = []string{
	"x.com", "twitter.com", "facebook.com", "fb.com", "instagram.com", "threads.net", "threads.com", "tiktok.com",
	"linkedin.com", "pinterest.com", "bsky.app", "line.me", "discord.gg", "discord.com", "slack.com", "telegram.org", "t.me",
	"youtube.com", "youtu.be", "nicovideo.jp", "nico.ms", "twitch.tv", "vimeo.com", "spotify.com", "soundcloud.com",
	"amazon.*", "amzn.to", "amzn.asia", "rakuten.co.jp", "ebay.com", "mercari.com", "booth.pm",
	"google.*", "goo.gl", "g.co", "googleusercontent.com", "gstatic.com", "googleapis.com", "bing.com", "yahoo.co.jp", "yahoo.com", "duckduckgo.com",
	"t.co", "bit.ly", "ow.ly", "buff.ly", "tinyurl.com", "is.gd", "lnkd.in", "dlvr.it", "ift.tt",
	"wikipedia.org", "wikimedia.org", "github.com", "githubusercontent.com", "gitlab.com", "apple.com", "microsoft.com",
	"b.hatena.ne.jp", "web.archive.org", "archive.org", "archive.ph", "doubleclick.net", "feedly.com", "feedburner.com",
	"gravatar.com", "wp.com", "cloudfront.net", "akamaihd.net", "dropbox.com", "docs.google.com", "notion.so",
}

// SiteKeyer maps URLs to site keys.
type SiteKeyer struct {
	platforms map[string]bool
	exact     []string
	wildcard  []string
}

// NewSiteKeyer builds a keyer; nil lists use the defaults.
func NewSiteKeyer(platforms, excluded []string) *SiteKeyer {
	if len(platforms) == 0 {
		platforms = DefaultPlatformHosts
	}
	if len(excluded) == 0 {
		excluded = DefaultExcludedDomains
	}
	k := &SiteKeyer{platforms: map[string]bool{}}
	for _, p := range platforms {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			k.platforms[strings.TrimPrefix(p, "www.")] = true
		}
	}
	for _, d := range excluded {
		d = strings.ToLower(strings.TrimSpace(d))
		switch {
		case d == "":
		case strings.HasSuffix(d, ".*"):
			k.wildcard = append(k.wildcard, strings.TrimSuffix(d, ".*"))
		default:
			k.exact = append(k.exact, d)
		}
	}
	return k
}

// normHost lowercases a host, drops "www." and keeps a non-default port.
func normHost(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	host = strings.TrimSuffix(host, ".")
	host = strings.TrimPrefix(host, "www.")
	if p := u.Port(); p != "" && p != "80" && p != "443" {
		return net.JoinHostPort(host, p)
	}
	return host
}

// Key returns the site key of an absolute http(s) URL. ok is false for
// unparsable URLs, bare platform hosts and IP-less garbage.
func (k *SiteKeyer) Key(raw string) (key string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", false
	}
	host := normHost(u)
	if !k.platforms[host] {
		return host, true
	}
	seg := strings.SplitN(strings.TrimPrefix(u.EscapedPath(), "/"), "/", 2)[0]
	if seg == "" {
		return "", false
	}
	if host == "medium.com" && !strings.HasPrefix(seg, "@") {
		// medium.com/<publication> is also a site; keep it as is.
		return host + "/" + seg, true
	}
	return host + "/" + seg, true
}

// Excluded reports whether the site key's host is on the exclusion list.
func (k *SiteKeyer) Excluded(key string) bool {
	host := key
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	for _, d := range k.exact {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	labels := strings.Split(host, ".")
	for _, name := range k.wildcard {
		for i, l := range labels {
			// The name must be the registrable label: followed by at most two
			// suffix labels (amazon.com, amazon.co.jp).
			if l == name && i < len(labels)-1 && len(labels)-1-i <= 2 {
				return true
			}
		}
	}
	return false
}

// SiteURLs returns the URLs to try for a site key's top page, https first.
func SiteURLs(key string) []string {
	return []string{"https://" + key + "/", "http://" + key + "/"}
}

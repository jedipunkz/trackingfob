// Package safehttp provides the outbound HTTP client used for every request
// to user-supplied or third-party URLs (docs/design.md 4.6). It rejects
// private, loopback, link-local and other internal addresses at connect time,
// so the check also applies to redirects and DNS rebinding.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// Limits (docs/design.md 4.6).
const (
	MaxBodyBytes   = 10 << 20
	MaxRedirects   = 5
	ConnectTimeout = 10 * time.Second
	TotalTimeout   = 30 * time.Second
)

// ProjectURL is advertised in the User-Agent.
const ProjectURL = "https://github.com/jedipunkz/trackingfob"

// ErrBlockedAddress is returned when the destination resolves to a blocked IP.
var ErrBlockedAddress = errors.New("destination address is not allowed")

// ErrBodyTooLarge is returned when a response exceeds MaxBodyBytes.
var ErrBodyTooLarge = errors.New("response body exceeds 10 MiB")

// blockedPrefixes are never reachable from the fetcher.
var blockedPrefixes = func() []netip.Prefix {
	list := []string{
		// IPv4
		"0.0.0.0/8",          // "this" network, unspecified
		"10.0.0.0/8",         // private
		"100.64.0.0/10",      // CGNAT
		"127.0.0.0/8",        // loopback
		"169.254.0.0/16",     // link-local, cloud metadata (169.254.169.254)
		"172.16.0.0/12",      // private
		"192.0.0.0/24",       // IETF protocol assignments
		"192.0.2.0/24",       // TEST-NET-1
		"192.88.99.0/24",     // 6to4 relay anycast
		"192.168.0.0/16",     // private
		"198.18.0.0/15",      // benchmarking
		"198.51.100.0/24",    // TEST-NET-2
		"203.0.113.0/24",     // TEST-NET-3
		"224.0.0.0/4",        // multicast
		"240.0.0.0/4",        // reserved
		"255.255.255.255/32", // broadcast
		// IPv6
		"::/128",        // unspecified
		"::1/128",       // loopback
		"::ffff:0:0/96", // IPv4-mapped (checked after unmapping as well)
		"64:ff9b::/96",  // NAT64
		"64:ff9b:1::/48",
		"100::/64",      // discard
		"2001::/32",     // Teredo
		"2001:db8::/32", // documentation
		"2002::/16",     // 6to4
		"fc00::/7",      // unique local (includes fd00:ec2::254 metadata)
		"fe80::/10",     // link-local
		"fec0::/10",     // site-local (deprecated)
		"ff00::/8",      // multicast
	}
	out := make([]netip.Prefix, 0, len(list))
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// IsBlocked reports whether connecting to addr is forbidden.
func IsBlocked(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	a := addr.Unmap()
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// dialControl runs right before connect(2) with the resolved address.
func dialControl(network, address string, _ syscall.RawConn) error {
	switch network {
	case "tcp4", "tcp6":
	default:
		return fmt.Errorf("%w: network %s", ErrBlockedAddress, network)
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, address)
	}
	if IsBlocked(ap.Addr()) {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, ap.Addr())
	}
	return nil
}

// Options configure a Client.
type Options struct {
	Version string
	// AllowPrivateNetworks disables the address check. Local testing only.
	AllowPrivateNetworks bool
	// Timeout overrides TotalTimeout when non-zero.
	Timeout time.Duration
}

// Client is the SSRF-safe HTTP client.
type Client struct {
	hc        *http.Client
	userAgent string
}

// New creates a Client.
func New(opts Options) *Client {
	dialer := &net.Dialer{Timeout: ConnectTimeout, KeepAlive: 30 * time.Second}
	if !opts.AllowPrivateNetworks {
		dialer.Control = dialControl
	}
	tr := &http.Transport{
		// Never use a proxy: the address check must see the real destination.
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   ConnectTimeout,
		ResponseHeaderTimeout: TotalTimeout,
		ExpectContinueTimeout: time.Second,
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = TotalTimeout
	}
	version := opts.Version
	if version == "" {
		version = "dev"
	}
	return &Client{
		hc: &http.Client{
			Transport:     tr,
			Timeout:       timeout,
			CheckRedirect: checkRedirect,
		},
		userAgent: fmt.Sprintf("trackingfob/%s (+%s)", version, ProjectURL),
	}
}

// UserAgent returns the User-Agent header value.
func (c *Client) UserAgent() string { return c.userAgent }

type redirectStateKey struct{}

type redirectState struct {
	permanent    bool
	permanentURL string
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > MaxRedirects {
		return fmt.Errorf("stopped after %d redirects", MaxRedirects)
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return fmt.Errorf("redirect to unsupported scheme %q", req.URL.Scheme)
	}
	if st, ok := req.Context().Value(redirectStateKey{}).(*redirectState); ok && st.permanent {
		if req.Response != nil && (req.Response.StatusCode == http.StatusMovedPermanently ||
			req.Response.StatusCode == http.StatusPermanentRedirect) {
			st.permanentURL = req.URL.String()
		} else {
			st.permanent = false
		}
	}
	return nil
}

// Response is a fully read HTTP response.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	// FinalURL is the URL after all redirects.
	FinalURL string
	// PermanentURL is set when the request was permanently redirected
	// (only 301/308 hops from the start); it is the last such target.
	PermanentURL string
}

// Get fetches rawURL with extra headers and reads at most MaxBodyBytes.
func (c *Client) Get(ctx context.Context, rawURL string, header http.Header) (*Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("URL has no host")
	}
	st := &redirectState{permanent: true}
	ctx = context.WithValue(ctx, redirectStateKey{}, st)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("User-Agent", c.userAgent)
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/feed+json, application/xml;q=0.9, text/xml;q=0.9, text/html;q=0.8, */*;q=0.5")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxBodyBytes {
		return nil, ErrBodyTooLarge
	}
	return &Response{
		StatusCode:   resp.StatusCode,
		Header:       resp.Header,
		Body:         body,
		FinalURL:     resp.Request.URL.String(),
		PermanentURL: st.permanentURL,
	}, nil
}

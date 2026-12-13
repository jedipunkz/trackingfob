// Package config loads the configuration from environment variables.
// Secret values are read from files whose paths are given in *_FILE variables.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Common holds the settings shared by trackingfob-server and trackingfob-fetcher.
type Common struct {
	LogLevel       slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	DBHost         string     `env:"DB_HOST" envDefault:"postgres"`
	DBPort         int        `env:"DB_PORT" envDefault:"5432"`
	DBUser         string     `env:"DB_USER" envDefault:"trackingfob"`
	DBName         string     `env:"DB_NAME" envDefault:"trackingfob"`
	DBSSLMode      string     `env:"DB_SSLMODE" envDefault:"disable"`
	DBPasswordFile string     `env:"DB_PASSWORD_FILE,required"`

	// AllowPrivateNetworks disables the SSRF protection of the outbound HTTP
	// client. Only for local testing against feeds served on loopback.
	AllowPrivateNetworks bool `env:"ALLOW_PRIVATE_NETWORKS" envDefault:"false"`

	// RetentionDays and RetentionMaxPerFeed implement docs/design.md 4.3.1.
	RetentionDays       int `env:"RETENTION_DAYS" envDefault:"180"`
	RetentionMaxPerFeed int `env:"RETENTION_MAX_PER_FEED" envDefault:"2000"`

	dbPassword string
}

// Server is the configuration of trackingfob-server.
type Server struct {
	Common

	ListenAddr string `env:"LISTEN_ADDR" envDefault:":8080"`
	// JWTSigningKeyFile is the Ed25519 private key (PKCS#8 PEM) that signs access tokens.
	JWTSigningKeyFile string `env:"JWT_SIGNING_KEY_FILE"`
	// JWTVerifyKeyFiles are extra Ed25519 keys (public or private PEM) accepted
	// for verification only, used while rotating the signing key.
	JWTVerifyKeyFiles []string `env:"JWT_VERIFY_KEY_FILES" envSeparator:","`
	// TrustedProxyCIDRs lists the peers whose X-Forwarded-For header is trusted.
	TrustedProxyCIDRs []string `env:"TRUSTED_PROXY_CIDRS" envSeparator:","`
	// CORSAllowedOrigins lists the origins (e.g. chrome-extension://<id>) allowed by CORS.
	CORSAllowedOrigins []string `env:"CORS_ALLOWED_ORIGINS" envSeparator:","`

	trustedProxies []netip.Prefix
}

// Fetcher is the configuration of trackingfob-fetcher.
type Fetcher struct {
	Common

	FetchConcurrency  int           `env:"FETCH_CONCURRENCY" envDefault:"32"`
	FetchPerHost      int           `env:"FETCH_PER_HOST_CONCURRENCY" envDefault:"2"`
	FetchPollInterval time.Duration `env:"FETCH_POLL_INTERVAL" envDefault:"15s"`

	DiscoveryHNDailyLimit       int      `env:"DISCOVERY_HN_DAILY_LIMIT" envDefault:"50"`
	DiscoveryMastodonDailyLimit int      `env:"DISCOVERY_MASTODON_DAILY_LIMIT" envDefault:"25"`
	DiscoveryHatenaDailyLimit   int      `env:"DISCOVERY_HATENA_DAILY_LIMIT" envDefault:"25"`
	DiscoveryExcludedDomains    []string `env:"DISCOVERY_EXCLUDED_DOMAINS" envSeparator:","`
	DiscoveryPlatformHosts      []string `env:"DISCOVERY_PLATFORM_HOSTS" envSeparator:","`
}

// LoadServer reads the server configuration from the environment.
func LoadServer() (*Server, error) {
	cfg, err := env.ParseAs[Server]()
	if err != nil {
		return nil, fmt.Errorf("parse environment: %w", err)
	}
	if err := cfg.Common.load(); err != nil {
		return nil, err
	}
	for _, s := range cfg.TrustedProxyCIDRs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		p, err := parsePrefix(s)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXY_CIDRS: %w", err)
		}
		cfg.trustedProxies = append(cfg.trustedProxies, p)
	}
	return &cfg, nil
}

// LoadFetcher reads the fetcher configuration from the environment.
func LoadFetcher() (*Fetcher, error) {
	cfg, err := env.ParseAs[Fetcher]()
	if err != nil {
		return nil, fmt.Errorf("parse environment: %w", err)
	}
	if err := cfg.Common.load(); err != nil {
		return nil, err
	}
	if cfg.FetchConcurrency < 1 || cfg.FetchPerHost < 1 {
		return nil, fmt.Errorf("FETCH_CONCURRENCY and FETCH_PER_HOST_CONCURRENCY must be positive")
	}
	if cfg.FetchPollInterval < time.Second {
		return nil, fmt.Errorf("FETCH_POLL_INTERVAL must be at least 1s")
	}
	return &cfg, nil
}

func (c *Common) load() error {
	pw, err := readSecret(c.DBPasswordFile)
	if err != nil {
		return fmt.Errorf("read DB_PASSWORD_FILE: %w", err)
	}
	c.dbPassword = pw
	if c.RetentionDays < 1 || c.RetentionMaxPerFeed < 1 {
		return fmt.Errorf("RETENTION_DAYS and RETENTION_MAX_PER_FEED must be positive")
	}
	return nil
}

// DatabaseURL returns the PostgreSQL connection URL. It contains the password
// and must not be logged.
func (c *Common) DatabaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.dbPassword),
		Host:     net.JoinHostPort(c.DBHost, strconv.Itoa(c.DBPort)),
		Path:     "/" + c.DBName,
		RawQuery: url.Values{"sslmode": {c.DBSSLMode}}.Encode(),
	}
	return u.String()
}

// TrustedProxies returns the parsed TRUSTED_PROXY_CIDRS.
func (s *Server) TrustedProxies() []netip.Prefix { return s.trustedProxies }

// parsePrefix accepts a CIDR or a single address.
func parsePrefix(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return netip.Prefix{}, err
		}
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}

// ReadSecret reads a secret file and strips the trailing newline.
func ReadSecret(path string) (string, error) { return readSecret(path) }

func readSecret(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // The path comes from the operator's configuration.
	if err != nil {
		return "", err
	}
	s := strings.TrimRight(string(b), "\r\n")
	if s == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return s, nil
}

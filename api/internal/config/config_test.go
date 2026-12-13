package config

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	pwFile := filepath.Join(dir, "db_password")
	// Trailing newline must be stripped; special characters must survive URL encoding.
	if err := os.WriteFile(pwFile, []byte("p@ss:w/rd?#\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_PASSWORD_FILE", pwFile)
	t.Setenv("DB_HOST", "db.internal")

	t.Setenv("TRUSTED_PROXY_CIDRS", "172.18.0.0/16, 10.0.0.5")

	cfg, err := LoadServer()
	if err != nil {
		t.Fatalf("LoadServer() error = %v", err)
	}
	if got := cfg.TrustedProxies(); len(got) != 2 || got[0].String() != "172.18.0.0/16" || got[1].String() != "10.0.0.5/32" {
		t.Errorf("TrustedProxies() = %v", got)
	}
	if cfg.RetentionDays != 180 || cfg.RetentionMaxPerFeed != 2000 || cfg.AllowPrivateNetworks {
		t.Errorf("unexpected defaults: %+v", cfg.Common)
	}
	fcfg, err := LoadFetcher()
	if err != nil {
		t.Fatalf("LoadFetcher() error = %v", err)
	}
	if fcfg.FetchConcurrency != 32 || fcfg.FetchPerHost != 2 || fcfg.DiscoveryHNDailyLimit != 50 {
		t.Errorf("unexpected fetcher defaults: %+v", fcfg)
	}
	u, err := url.Parse(cfg.DatabaseURL())
	if err != nil {
		t.Fatalf("DatabaseURL() is not a URL: %v", err)
	}
	if pw, _ := u.User.Password(); pw != "p@ss:w/rd?#" {
		t.Errorf("password = %q, want %q", pw, "p@ss:w/rd?#")
	}
	if u.Host != "db.internal:5432" {
		t.Errorf("host = %q, want db.internal:5432", u.Host)
	}
	if u.Path != "/trackingfob" {
		t.Errorf("path = %q, want /trackingfob", u.Path)
	}
	if got := u.Query().Get("sslmode"); got != "disable" {
		t.Errorf("sslmode = %q, want disable", got)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		pwFile string
	}{
		{name: "DB_PASSWORD_FILE missing", pwFile: ""},
		{name: "secret file does not exist", pwFile: filepath.Join(dir, "nope")},
		{name: "secret file is empty", pwFile: empty},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.pwFile == "" {
				os.Unsetenv("DB_PASSWORD_FILE")
			} else {
				t.Setenv("DB_PASSWORD_FILE", tt.pwFile)
			}
			if _, err := LoadServer(); err == nil {
				t.Fatal("LoadServer() error = nil, want error")
			}
		})
	}
}

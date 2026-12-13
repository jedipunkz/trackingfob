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

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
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
			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}

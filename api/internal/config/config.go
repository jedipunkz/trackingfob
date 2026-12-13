// Package config loads the server configuration from environment variables.
// Secret values are read from files whose paths are given in *_FILE variables.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/caarlos0/env/v11"
)

// Config is the configuration of trackingfob-server.
type Config struct {
	ListenAddr     string     `env:"LISTEN_ADDR" envDefault:":8080"`
	LogLevel       slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	DBHost         string     `env:"DB_HOST" envDefault:"postgres"`
	DBPort         int        `env:"DB_PORT" envDefault:"5432"`
	DBUser         string     `env:"DB_USER" envDefault:"trackingfob"`
	DBName         string     `env:"DB_NAME" envDefault:"trackingfob"`
	DBSSLMode      string     `env:"DB_SSLMODE" envDefault:"disable"`
	DBPasswordFile string     `env:"DB_PASSWORD_FILE,required"`

	dbPassword string
}

// Load reads the configuration from the environment and the secret files.
func Load() (*Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return nil, fmt.Errorf("parse environment: %w", err)
	}
	pw, err := readSecret(cfg.DBPasswordFile)
	if err != nil {
		return nil, fmt.Errorf("read DB_PASSWORD_FILE: %w", err)
	}
	cfg.dbPassword = pw
	return &cfg, nil
}

// DatabaseURL returns the PostgreSQL connection URL. It contains the password
// and must not be logged.
func (c *Config) DatabaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.dbPassword),
		Host:     net.JoinHostPort(c.DBHost, strconv.Itoa(c.DBPort)),
		Path:     "/" + c.DBName,
		RawQuery: url.Values{"sslmode": {c.DBSSLMode}}.Encode(),
	}
	return u.String()
}

func readSecret(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	s := strings.TrimRight(string(b), "\r\n")
	if s == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return s, nil
}

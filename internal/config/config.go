// Package config persists CLI state (the Prodia API token, the base URL
// override) to the user's config dir, with PRODIA_TOKEN / PRODIA_BASE_URL
// environment variables taking precedence at read time.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	EnvToken   = "PRODIA_TOKEN"
	EnvBaseURL = "PRODIA_BASE_URL"
)

// Config is the on-disk shape.
type Config struct {
	Token   string `json:"token,omitempty"`
	BaseURL string `json:"base_url,omitempty"`
}

// Path returns the absolute path to the config file (creating parent dirs is
// the caller's responsibility — see Save).
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "prodia", "config.json"), nil
}

// Load reads the config file. A missing file is not an error — it returns a
// zero-value Config.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", p, err)
	}
	return &c, nil
}

// Save writes the config file with 0600 permissions.
func Save(c *Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// Clear removes the config file. Missing-file is not an error.
func Clear() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Resolved is the effective config after applying env-var overrides.
type Resolved struct {
	Token      string
	BaseURL    string
	TokenFrom  string // "env" or "file"
	HasToken   bool
	ConfigPath string
}

// Resolve loads the config file and overlays env vars. Token from env wins.
func Resolve() (*Resolved, error) {
	c, err := Load()
	if err != nil {
		return nil, err
	}
	p, _ := Path()
	r := &Resolved{
		Token:      c.Token,
		BaseURL:    c.BaseURL,
		ConfigPath: p,
		TokenFrom:  "file",
	}
	if t := os.Getenv(EnvToken); t != "" {
		r.Token = t
		r.TokenFrom = "env"
	}
	if u := os.Getenv(EnvBaseURL); u != "" {
		r.BaseURL = u
	}
	r.HasToken = r.Token != ""
	return r, nil
}

// MaskToken returns a redacted preview safe for logs (e.g. "sk_…abcd").
func MaskToken(t string) string {
	if t == "" {
		return ""
	}
	if len(t) <= 8 {
		return "•••"
	}
	return t[:4] + "…" + t[len(t)-4:]
}

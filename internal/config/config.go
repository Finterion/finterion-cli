// Package config manages persistent CLI configuration: profiles, API URLs,
// output format defaults. Secrets (PATs) live in package auth, not here.
package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	DefaultProfile = "default"
	DefaultAPIURL  = "https://api.finterion.com"
	DefaultOutput  = "text"

	envPrefix    = "FINTERION_"
	envToken     = "FINTERION_TOKEN"
	envAPIURL    = "FINTERION_API_URL"
	envProfile   = "FINTERION_PROFILE"
	envOutput    = "FINTERION_OUTPUT"
	envConfigDir = "FINTERION_CONFIG_DIR"
)

// Profile is a single named environment.
type Profile struct {
	APIURL  string `yaml:"api_url"`
	UserID  int64  `yaml:"user_id,omitempty"`
	Email   string `yaml:"email,omitempty"`
	OrgID   int64  `yaml:"org_id,omitempty"`
	OrgName string `yaml:"org_name,omitempty"`
}

// File is the on-disk shape of config.yaml.
type File struct {
	CurrentProfile string             `yaml:"current_profile"`
	Profiles       map[string]Profile `yaml:"profiles"`
}

// Config is the in-memory resolved configuration for one command invocation.
type Config struct {
	File        File
	ProfileName string
	Profile     Profile
	Output      string
	configPath  string
	configDir   string
}

// LoadOptions are command-line overrides that beat env vars and the file.
type LoadOptions struct {
	ProfileOverride string
	APIURLOverride  string
	OutputOverride  string
}

// Load resolves config from file + env + flags. Missing file is fine — we
// return defaults so first-run commands like `login` work.
func Load(opts LoadOptions) (*Config, error) {
	dir, err := configDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "config.yaml")

	file := File{
		CurrentProfile: DefaultProfile,
		Profiles:       map[string]Profile{},
	}

	if data, err := os.ReadFile(path); err == nil {
		if err := yaml.Unmarshal(data, &file); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		if file.Profiles == nil {
			file.Profiles = map[string]Profile{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	// Profile precedence: flag > env > file.current_profile > "default".
	profileName := strings.TrimSpace(opts.ProfileOverride)
	if profileName == "" {
		profileName = strings.TrimSpace(os.Getenv(envProfile))
	}
	if profileName == "" {
		profileName = file.CurrentProfile
	}
	if profileName == "" {
		profileName = DefaultProfile
	}

	prof, ok := file.Profiles[profileName]
	if !ok {
		prof = Profile{APIURL: DefaultAPIURL}
	}
	if prof.APIURL == "" {
		prof.APIURL = DefaultAPIURL
	}

	// API URL precedence: flag > env > profile.
	if v := strings.TrimSpace(opts.APIURLOverride); v != "" {
		prof.APIURL = v
	} else if v := strings.TrimSpace(os.Getenv(envAPIURL)); v != "" {
		prof.APIURL = v
	}

	// Output precedence: flag > env > default.
	output := strings.TrimSpace(opts.OutputOverride)
	if output == "" {
		output = strings.TrimSpace(os.Getenv(envOutput))
	}
	if output == "" {
		output = DefaultOutput
	}
	if output != "text" && output != "json" {
		return nil, fmt.Errorf("invalid --output value %q (want text|json)", output)
	}

	return &Config{
		File:        file,
		ProfileName: profileName,
		Profile:     prof,
		Output:      output,
		configPath:  path,
		configDir:   dir,
	}, nil
}

// Path returns the path of the config.yaml file (may not exist yet).
func (c *Config) Path() string { return c.configPath }

// Dir returns the directory containing config.yaml + credentials.
func (c *Config) Dir() string { return c.configDir }

// Save persists the in-memory File to disk with mode 0600.
func (c *Config) Save() error {
	if err := os.MkdirAll(c.configDir, 0o700); err != nil {
		return fmt.Errorf("mkdir %s: %w", c.configDir, err)
	}
	data, err := yaml.Marshal(&c.File)
	if err != nil {
		return err
	}
	return os.WriteFile(c.configPath, data, 0o600)
}

// SetProfile inserts/updates a profile and (optionally) makes it active.
func (c *Config) SetProfile(name string, p Profile, makeCurrent bool) {
	if c.File.Profiles == nil {
		c.File.Profiles = map[string]Profile{}
	}
	c.File.Profiles[name] = p
	if makeCurrent {
		c.File.CurrentProfile = name
	}
}

// EnvToken returns the FINTERION_TOKEN env override (if set).
func EnvToken() string { return strings.TrimSpace(os.Getenv(envToken)) }

func configDir() (string, error) {
	if v := os.Getenv(envConfigDir); v != "" {
		return v, nil
	}
	// Honour XDG_CONFIG_HOME on macOS/Linux; APPDATA on Windows.
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "finterion"), nil
	}
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		// Windows path style.
		return filepath.Join(appdata, "Finterion"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "finterion"), nil
}

// --- context helpers ---

type ctxKey int

const cfgKey ctxKey = 1

// WithConfig attaches the resolved Config to the context.
func WithConfig(ctx context.Context, c *Config) context.Context {
	return context.WithValue(ctx, cfgKey, c)
}

// FromContext returns the Config attached to the context. Panics if missing,
// because every command should be wrapped by the root PreRun.
func FromContext(ctx context.Context) *Config {
	c, ok := ctx.Value(cfgKey).(*Config)
	if !ok {
		panic("config.FromContext: no config on context (root PreRun missing?)")
	}
	return c
}

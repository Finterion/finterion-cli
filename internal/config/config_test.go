package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(envConfigDir, dir)
	t.Setenv(envProfile, "")
	t.Setenv(envAPIURL, "")
	t.Setenv(envOutput, "")

	c, err := Load(LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if c.ProfileName != DefaultProfile {
		t.Errorf("profile = %q", c.ProfileName)
	}
	if c.Profile.APIURL != DefaultAPIURL {
		t.Errorf("api_url = %q", c.Profile.APIURL)
	}
}

func TestPrecedence_FlagBeatsEnvBeatsFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(envConfigDir, dir)
	t.Setenv(envAPIURL, "")
	t.Setenv(envProfile, "")
	t.Setenv(envOutput, "")

	// File: profile "default" with one URL.
	yaml := `
current_profile: default
profiles:
  default:
    api_url: https://from-file.example.com
`
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}

	// Env wins over file.
	t.Setenv(envAPIURL, "https://from-env.example.com")
	c, _ := Load(LoadOptions{})
	if c.Profile.APIURL != "https://from-env.example.com" {
		t.Errorf("env should win, got %q", c.Profile.APIURL)
	}

	// Flag wins over env.
	c, _ = Load(LoadOptions{APIURLOverride: "https://from-flag.example.com"})
	if c.Profile.APIURL != "https://from-flag.example.com" {
		t.Errorf("flag should win, got %q", c.Profile.APIURL)
	}
}

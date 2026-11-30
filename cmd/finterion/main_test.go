package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/finterion/cli/internal/cli"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name          string
		args          []string
		code          int
		invalidConfig bool
	}{
		{name: "help", args: []string{"--help"}, code: cli.ExitOK},
		{name: "version", args: []string{"--version"}, code: cli.ExitOK},
		{name: "unknown flag", args: []string{"--not-a-flag"}, code: cli.ExitUsage},
		{name: "unknown command", args: []string{"not-a-command"}, code: cli.ExitUsage},
		{name: "typed error", args: []string{"profiles", "use", "missing"}, code: cli.ExitUsage},
		{name: "invalid config", args: []string{"profiles"}, code: cli.ExitDataErr, invalidConfig: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			configDir := t.TempDir()
			t.Setenv("FINTERION_CONFIG_DIR", configDir)
			t.Setenv("FINTERION_TOKEN", "")
			t.Setenv("FINTERION_PROFILE", "")
			if tc.invalidConfig {
				if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte("[invalid"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			originalArgs := os.Args
			os.Args = append([]string{"finterion"}, tc.args...)
			t.Cleanup(func() { os.Args = originalArgs })

			if code := run(); code != tc.code {
				t.Fatalf("run() = %d, want %d", code, tc.code)
			}
		})
	}
}

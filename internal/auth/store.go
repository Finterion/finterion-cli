package auth

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

// keyringService is the namespace under which we store tokens in the OS
// secret store. Profile name is used as the "user/account" key.
const keyringService = "com.finterion.cli"

// Store reads and writes PATs. It prefers the OS keyring and falls back to a
// 0600 file when no keyring is available (headless Linux, CI, Docker, …).
type Store struct {
	// Dir is the directory that holds the credentials fallback file. Usually
	// the same dir as config.yaml.
	Dir string
}

// NewStore returns a Store rooted at the given config directory.
func NewStore(dir string) *Store { return &Store{Dir: dir} }

// LoadResult describes where a token was found.
type LoadResult struct {
	Token        string
	FromKeyring  bool
	FromFile     bool
	FromEnv      bool
}

// Load resolves the active PAT for `profile`. Resolution order:
//
//	FINTERION_TOKEN env > keyring > fallback file.
//
// Returns os.ErrNotExist if no token is available anywhere.
func (s *Store) Load(profile string) (*LoadResult, error) {
	if t := os.Getenv("FINTERION_TOKEN"); t != "" {
		return &LoadResult{Token: t, FromEnv: true}, nil
	}
	if t, err := keyring.Get(keyringService, profile); err == nil {
		return &LoadResult{Token: t, FromKeyring: true}, nil
	} else if !errors.Is(err, keyring.ErrNotFound) {
		// Real error (no keyring at all, dbus missing on Linux, …) — fall
		// through to the file.
	}
	if t, err := s.readFile(profile); err == nil {
		return &LoadResult{Token: t, FromFile: true}, nil
	}
	return nil, os.ErrNotExist
}

// Save persists `token` for `profile`. Returns true if a keyring was used,
// false if we fell back to the file (so the CLI can warn the user once).
func (s *Store) Save(profile, token string) (usedKeyring bool, err error) {
	if err := keyring.Set(keyringService, profile, token); err == nil {
		// Best-effort: clean up any stale file copy.
		_ = os.Remove(s.filePath(profile))
		return true, nil
	}
	return false, s.writeFile(profile, token)
}

// Delete removes the token from both keyring and file (whichever exists).
func (s *Store) Delete(profile string) error {
	var firstErr error
	if err := keyring.Delete(keyringService, profile); err != nil &&
		!errors.Is(err, keyring.ErrNotFound) {
		firstErr = err
	}
	if err := os.Remove(s.filePath(profile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		if firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// ---- fallback file ----
//
// Format: a tiny YAML-ish file
//
//	# Finterion CLI credentials (mode 0600). Do not commit.
//	<profile>: <token>
//	<profile>: <token>

func (s *Store) filePath(_ string) string {
	return filepath.Join(s.Dir, "credentials")
}

func (s *Store) readFile(profile string) (string, error) {
	data, err := os.ReadFile(s.filePath(profile))
	if err != nil {
		return "", err
	}
	for _, line := range splitLines(string(data)) {
		k, v, ok := splitKV(line)
		if !ok {
			continue
		}
		if k == profile {
			return v, nil
		}
	}
	return "", os.ErrNotExist
}

func (s *Store) writeFile(profile, token string) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return fmt.Errorf("mkdir %s: %w", s.Dir, err)
	}
	path := s.filePath(profile)

	// Read existing entries, replace/insert ours, rewrite atomically.
	existing := map[string]string{}
	if data, err := os.ReadFile(path); err == nil {
		for _, line := range splitLines(string(data)) {
			if k, v, ok := splitKV(line); ok {
				existing[k] = v
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	existing[profile] = token

	var buf []byte
	buf = append(buf, "# Finterion CLI credentials (mode 0600). Do not commit.\n"...)
	for k, v := range existing {
		buf = append(buf, fmt.Sprintf("%s: %s\n", k, v)...)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func splitKV(line string) (string, string, bool) {
	for i := 0; i < len(line); i++ {
		if line[i] == '#' {
			return "", "", false
		}
		if line[i] == ':' {
			k := trimSpace(line[:i])
			v := trimSpace(line[i+1:])
			if k == "" || v == "" {
				return "", "", false
			}
			return k, v, true
		}
	}
	return "", "", false
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

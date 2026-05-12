// Package iafbt reads and validates `.iafbt` backtest folders produced by
// algorithm developers' local runs.
//
// An `.iafbt` is a directory whose name ends in `.iafbt` and that contains a
// `manifest.json` describing the run plus an arbitrary tree of artifacts.
// The walker enforces a few safety rules: no symlinks escaping the root, a
// per-file size cap, and a total size cap.
package iafbt

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ManifestFile is the well-known filename inside the folder.
const ManifestFile = "manifest.json"

// Manifest is the contract between local backtest runners and the platform.
// We deliberately keep the schema small in Phase 1; the order-service team
// owns the final shape.
type Manifest struct {
	SchemaVersion string         `json:"schema_version"`
	AlgorithmID   string         `json:"algorithm_id"`
	Name          string         `json:"name,omitempty"`
	Tags          []string       `json:"tags,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

// Folder is a fully-validated, ready-to-upload `.iafbt` directory.
type Folder struct {
	Root     string     // absolute path
	Manifest Manifest
	Files    []FileEntry // every regular file under Root, excluding manifest.json
}

// FileEntry describes one artifact file.
type FileEntry struct {
	AbsPath string // absolute on-disk path
	RelPath string // path relative to Root, forward-slash separated, used as the storage key
	Size    int64
}

// Limits caps file sizes during validation. Pass zero values to disable.
type Limits struct {
	PerFileBytes  int64
	TotalBytes    int64
}

// Open validates and loads an `.iafbt` folder. It does not touch the network.
func Open(path string, lim Limits) (*Folder, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}
	if !strings.HasSuffix(strings.ToLower(abs), ".iafbt") {
		return nil, fmt.Errorf("%s does not have an .iafbt suffix", abs)
	}

	manifestPath := filepath.Join(abs, ManifestFile)
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ManifestFile, err)
	}
	var m Manifest
	if err := json.Unmarshal(rawManifest, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", ManifestFile, err)
	}
	if err := validateManifest(&m); err != nil {
		return nil, err
	}

	files, err := walk(abs, lim)
	if err != nil {
		return nil, err
	}

	return &Folder{Root: abs, Manifest: m, Files: files}, nil
}

func validateManifest(m *Manifest) error {
	if strings.TrimSpace(m.AlgorithmID) == "" {
		return errors.New("manifest.json: algorithm_id is required")
	}
	for _, t := range m.Tags {
		if strings.TrimSpace(t) == "" {
			return errors.New("manifest.json: tags must not contain empty strings")
		}
	}
	return nil
}

func walk(root string, lim Limits) ([]FileEntry, error) {
	var (
		out   []FileEntry
		total int64
	)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}

		// Reject symlinks that escape `root` — path-traversal guard.
		// We use Lstat to detect symlinks, then resolve and re-check.
		info, lerr := os.Lstat(path)
		if lerr != nil {
			return lerr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			resolved, rerr := filepath.EvalSymlinks(path)
			if rerr != nil {
				return fmt.Errorf("resolve symlink %s: %w", path, rerr)
			}
			rel, rerr := filepath.Rel(root, resolved)
			if rerr != nil || strings.HasPrefix(rel, "..") {
				return fmt.Errorf("symlink %s escapes the .iafbt root", path)
			}
			// Stat the resolved target so we treat it as a regular file/dir.
			info, lerr = os.Stat(resolved)
			if lerr != nil {
				return lerr
			}
		}

		if info.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		// Skip the top-level manifest — it's uploaded as part of study creation.
		if filepath.ToSlash(rel) == ManifestFile {
			return nil
		}

		size := info.Size()
		if lim.PerFileBytes > 0 && size > lim.PerFileBytes {
			return fmt.Errorf("file %s (%d bytes) exceeds per-file limit (%d bytes)",
				rel, size, lim.PerFileBytes)
		}
		total += size
		if lim.TotalBytes > 0 && total > lim.TotalBytes {
			return fmt.Errorf("total upload size exceeds account limit (%d bytes)",
				lim.TotalBytes)
		}

		out = append(out, FileEntry{
			AbsPath: path,
			RelPath: filepath.ToSlash(rel),
			Size:    size,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

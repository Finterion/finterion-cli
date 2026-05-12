package iafbt

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpen_HappyPath(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "demo.iafbt")
	mustMkdir(t, filepath.Join(root, "logs"))

	manifest := Manifest{
		SchemaVersion: "1",
		AlgorithmID:   "momentum-v3",
		Tags:          []string{"research", "daily"},
	}
	mustWriteJSON(t, filepath.Join(root, ManifestFile), manifest)
	mustWrite(t, filepath.Join(root, "trades.parquet"), []byte("payload"))
	mustWrite(t, filepath.Join(root, "logs", "algorithm.log"), []byte("hello"))

	f, err := Open(root, Limits{PerFileBytes: 1 << 20, TotalBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if f.Manifest.AlgorithmID != "momentum-v3" {
		t.Errorf("algorithm_id = %q", f.Manifest.AlgorithmID)
	}
	if len(f.Files) != 2 {
		t.Errorf("got %d files, want 2: %+v", len(f.Files), f.Files)
	}
}

func TestOpen_RejectsMissingAlgorithmID(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "bad.iafbt")
	mustMkdir(t, root)
	mustWriteJSON(t, filepath.Join(root, ManifestFile), Manifest{})
	if _, err := Open(root, Limits{}); err == nil {
		t.Error("expected error for empty algorithm_id")
	}
}

func TestOpen_RejectsBadSuffix(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(dir, Limits{}); err == nil {
		t.Error("expected error for non-.iafbt directory")
	}
}

func TestOpen_PerFileLimit(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "big.iafbt")
	mustMkdir(t, root)
	mustWriteJSON(t, filepath.Join(root, ManifestFile), Manifest{AlgorithmID: "x"})
	mustWrite(t, filepath.Join(root, "huge.bin"), make([]byte, 1024))
	if _, err := Open(root, Limits{PerFileBytes: 100}); err == nil {
		t.Error("expected per-file limit violation")
	}
}

// --- helpers ---

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}
func mustWrite(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
func mustWriteJSON(t *testing.T, p string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, p, b)
}

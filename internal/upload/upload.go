// Package upload implements the streaming, retrying, parallel artifact
// uploader used by `finterion backtest upload`.
package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"time"

	"github.com/finterion/cli/internal/api"
	"github.com/finterion/cli/internal/iafbt"
	"github.com/finterion/cli/internal/ui"
	"golang.org/x/sync/errgroup"
)

// Options tweak retry/backoff and concurrency.
type Options struct {
	Concurrency  int
	MaxAttempts  int
	BackoffMin   time.Duration
	BackoffMax   time.Duration
	PerFileLimit time.Duration
}

// DefaultOptions match the design document.
func DefaultOptions() Options {
	return Options{
		Concurrency:  4,
		MaxAttempts:  6,
		BackoffMin:   250 * time.Millisecond,
		BackoffMax:   30 * time.Second,
		PerFileLimit: 1 * time.Hour,
	}
}

// Run uploads every file in `folder` to `runID` using `client`. Progress is
// printed via the ui package.
func Run(ctx context.Context, client *api.Client, runID string, folder *iafbt.Folder, opts Options) error {
	if opts.Concurrency <= 0 {
		opts = DefaultOptions()
	}

	g, gctx := errgroup.WithContext(ctx)
	sem := make(chan struct{}, opts.Concurrency)

	for _, f := range folder.Files {
		f := f
		sem <- struct{}{}
		g.Go(func() error {
			defer func() { <-sem }()
			return uploadOne(gctx, client, runID, f, opts)
		})
	}
	return g.Wait()
}

func uploadOne(ctx context.Context, client *api.Client, runID string, f iafbt.FileEntry, opts Options) error {
	bar := ui.NewProgressBar(f.RelPath, f.Size)
	defer bar.Finish()

	// Hash first (streamed), so we can short-circuit if the server already
	// has this (path, sha256) pair.
	sum, err := hashFile(f.AbsPath)
	if err != nil {
		return fmt.Errorf("hash %s: %w", f.RelPath, err)
	}

	fileCtx, cancel := context.WithTimeout(ctx, opts.PerFileLimit)
	defer cancel()

	var lastErr error
	for attempt := 1; attempt <= opts.MaxAttempts; attempt++ {
		err := postOnce(fileCtx, client, runID, f, sum, bar)
		if err == nil {
			return nil
		}
		lastErr = err

		// 4xx (except 429) are not retried.
		if !api.IsRetryable(err) {
			return fmt.Errorf("upload %s: %w", f.RelPath, err)
		}
		if attempt == opts.MaxAttempts {
			break
		}
		sleep := backoff(attempt, opts)
		ui.Debugf(1, "upload %s attempt %d failed: %v — retrying in %s",
			f.RelPath, attempt, err, sleep)
		select {
		case <-fileCtx.Done():
			return fileCtx.Err()
		case <-time.After(sleep):
		}
	}
	return fmt.Errorf("upload %s: gave up after %d attempts: %w",
		f.RelPath, opts.MaxAttempts, lastErr)
}

// postOnce performs a single multipart upload attempt. We re-open the file
// each time so retries always send the full body.
func postOnce(
	ctx context.Context,
	client *api.Client,
	runID string,
	f iafbt.FileEntry,
	sum string,
	bar *ui.ProgressBar,
) error {
	fp, err := os.Open(f.AbsPath)
	if err != nil {
		return err
	}
	defer fp.Close()

	contentType := mime.TypeByExtension(filepath.Ext(f.AbsPath))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// Build multipart body in memory? No — for big files we stream. We use
	// an io.Pipe so the multipart writer feeds the HTTP body directly.
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)

	go func() {
		defer pw.Close()
		defer mw.Close()

		_ = mw.WriteField("path", f.RelPath)
		_ = mw.WriteField("content_type", contentType)
		_ = mw.WriteField("sha256", sum)

		hdr := make(textproto.MIMEHeader)
		hdr.Set("Content-Disposition",
			fmt.Sprintf(`form-data; name="file"; filename=%q`, filepath.Base(f.AbsPath)))
		hdr.Set("Content-Type", contentType)

		fw, err := mw.CreatePart(hdr)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(fw, &progressReader{r: fp, bar: bar}); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
	}()

	url := fmt.Sprintf("%s/v1/runs/%s/artifacts", client.BaseURL().String(), runID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, pr)
	if err != nil {
		return err
	}
	client.ApplyHeaders(req, mw.FormDataContentType())
	// Helpful for a future server-side resumable-upload implementation.
	req.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", f.Size-1, f.Size))

	resp, err := client.HTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		// Server says "already have it" — idempotent skip.
		return nil
	}
	if resp.StatusCode == http.StatusCreated {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return &api.APIError{
		Status:    resp.StatusCode,
		RequestID: resp.Header.Get("X-Request-Id"),
		Method:    http.MethodPost,
		Path:      "/v1/runs/" + runID + "/artifacts",
		Body:      string(body),
	}
}

// backoff returns exponential delay with full jitter, capped at opts.BackoffMax.
func backoff(attempt int, opts Options) time.Duration {
	exp := opts.BackoffMin << (attempt - 1)
	if exp > opts.BackoffMax || exp <= 0 {
		exp = opts.BackoffMax
	}
	// Full jitter.
	return time.Duration(rand.Int63n(int64(exp)))
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type progressReader struct {
	r   io.Reader
	bar *ui.ProgressBar
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.bar.Add(int64(n))
	}
	return n, err
}

// ensure imports we may not otherwise reference are kept honest.
var _ = bytes.NewReader
var _ = errors.New

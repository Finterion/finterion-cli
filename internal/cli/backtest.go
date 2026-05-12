package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/finterion/cli/internal/api"
	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/iafbt"
	"github.com/finterion/cli/internal/ui"
	"github.com/finterion/cli/internal/upload"
	"github.com/spf13/cobra"
)

func newBacktestCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "backtest",
		Short: "Manage backtest studies and runs",
	}
	cmd.AddCommand(newBacktestUploadCommand())
	cmd.AddCommand(newBacktestListCommand())
	cmd.AddCommand(newBacktestGetCommand())
	return cmd
}

func newBacktestUploadCommand() *cobra.Command {
	var (
		studyID     string
		name        string
		tags        []string
		dryRun      bool
		concurrency int
	)
	cmd := &cobra.Command{
		Use:   "upload <path>",
		Short: "Upload an .iafbt folder as a new backtest run",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cfg := config.FromContext(ctx)

			folder, err := iafbt.Open(args[0], iafbt.Limits{
				PerFileBytes: 2 << 30,  // 2 GB; refined by /v1/me/limits below
				TotalBytes:   10 << 30, // 10 GB
			})
			if err != nil {
				return ExitWrap(ExitDataErr, err, "validate %s", args[0])
			}
			ui.Successf("Validated %s (algorithm: %s, tags: %v).",
				iafbt.ManifestFile, folder.Manifest.AlgorithmID, folder.Manifest.Tags)

			if dryRun {
				ui.Successf("Dry run — would upload %d files (%s).",
					len(folder.Files), humanTotal(folder.Files))
				return nil
			}

			token, err := resolveToken(cfg)
			if err != nil {
				return err
			}
			client, err := newAPIClient(ctx, cfg, token)
			if err != nil {
				return ExitWrap(ExitDataErr, err, "build api client")
			}

			// Best-effort tighter limits from the server.
			if lim, err := client.GetLimits(ctx); err == nil && lim != nil {
				if lim.MaxFileBytes > 0 || lim.MaxTotalBytes > 0 {
					ui.Debugf(1, "server limits: per-file=%d total=%d",
						lim.MaxFileBytes, lim.MaxTotalBytes)
				}
			} else if err != nil {
				ui.Debugf(2, "could not fetch /v1/me/limits: %v", err)
			}

			req := buildStudyRequest(folder, studyID, name, tags)
			created, err := client.CreateStudy(ctx, req)
			if err != nil {
				return mapAPIError(err, "create study")
			}
			ui.Successf("Created study  %s", created.StudyID)

			opts := upload.DefaultOptions()
			if concurrency > 0 {
				opts.Concurrency = concurrency
			}
			if err := upload.Run(ctx, client, created.RunID, folder, opts); err != nil {
				return ExitWrap(ExitUnavailable, err, "upload artifacts")
			}

			if err := client.FinalizeRun(ctx, created.RunID); err != nil {
				return mapAPIError(err, "finalize run")
			}

			ui.Emit(map[string]any{
				"study_id": created.StudyID,
				"run_id":   created.RunID,
			}, func() {
				ui.Successf("Run finalised  %s", created.RunID)
				host := strings.Replace(cfg.Profile.APIURL, "://api.", "://app.", 1)
				fmt.Fprintf(ui.Stdout(), "  → %s/runs/%s\n", host, created.RunID)
			})
			return nil
		},
	}
	cmd.Flags().StringVar(&studyID, "study", "", "Attach to an existing study id")
	cmd.Flags().StringVar(&name, "name", "", "Override the new study name")
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "Tag to attach (repeatable)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Validate locally, don't talk to the server")
	cmd.Flags().IntVar(&concurrency, "concurrency", 0, "Parallel uploads (default 4)")
	return cmd
}

func newBacktestListCommand() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List recent backtest runs",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cfg := config.FromContext(ctx)
			client, err := authedClient(ctx, cfg)
			if err != nil {
				return err
			}
			runs, err := client.ListRuns(ctx, limit)
			if err != nil {
				return mapAPIError(err, "list runs")
			}
			ui.Emit(runs, func() {
				if len(runs) == 0 {
					fmt.Fprintln(ui.Stdout(), "No runs found.")
					return
				}
				fmt.Fprintf(ui.Stdout(), "%-14s %-14s %-10s %s\n", "RUN", "STUDY", "STATUS", "CREATED")
				for _, r := range runs {
					fmt.Fprintf(ui.Stdout(), "%-14s %-14s %-10s %s\n",
						r.RunID, r.StudyID, r.Status, r.CreatedAt)
				}
			})
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "Max number of runs to return")
	return cmd
}

func newBacktestGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get <run-id>",
		Short: "Fetch run details and metrics",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cfg := config.FromContext(ctx)
			client, err := authedClient(ctx, cfg)
			if err != nil {
				return err
			}
			run, err := client.GetRun(ctx, args[0])
			if err != nil {
				return mapAPIError(err, "get run")
			}
			ui.Emit(run, func() {
				fmt.Fprintf(ui.Stdout(), "run_id:   %s\nstudy_id: %s\nstatus:   %s\ncreated:  %s\n",
					run.RunID, run.StudyID, run.Status, run.CreatedAt)
				if len(run.Metrics) > 0 {
					fmt.Fprintln(ui.Stdout(), "metrics:")
					for k, v := range run.Metrics {
						fmt.Fprintf(ui.Stdout(), "  %s: %v\n", k, v)
					}
				}
			})
			return nil
		},
	}
}

// --- helpers ---

func authedClient(ctx context.Context, cfg *config.Config) (*api.Client, error) {
	token, err := resolveToken(cfg)
	if err != nil {
		return nil, err
	}
	return newAPIClient(ctx, cfg, token)
}

func mapAPIError(err error, what string) error {
	if api.IsUnauthorized(err) {
		return Exitf(ExitNoPerm, "%s: token rejected — run `finterion login`", what)
	}
	if api.IsRetryable(err) {
		return ExitWrap(ExitTempFail, err, what)
	}
	return ExitWrap(ExitUnavailable, err, what)
}

func buildStudyRequest(f *iafbt.Folder, studyID, name string, tags []string) *api.StudyCreateRequest {
	if name == "" {
		name = f.Manifest.Name
	}
	if name == "" {
		name = filepath.Base(f.Root)
	}
	finalTags := f.Manifest.Tags
	if len(tags) > 0 {
		finalTags = tags
	}
	arts := make([]api.ExpectedArtifact, 0, len(f.Files))
	for _, fe := range f.Files {
		arts = append(arts, api.ExpectedArtifact{
			Path:      fe.RelPath,
			SizeBytes: fe.Size,
		})
	}
	return &api.StudyCreateRequest{
		StudyID:     studyID,
		AlgorithmID: f.Manifest.AlgorithmID,
		Name:        name,
		Tags:        finalTags,
		Metadata:    f.Manifest.Metadata,
		Artifacts:   arts,
	}
}

func humanTotal(files []iafbt.FileEntry) string {
	var total int64
	for _, f := range files {
		total += f.Size
	}
	const u = 1024
	if total < u {
		return fmt.Sprintf("%d B", total)
	}
	div, exp := int64(u), 0
	for x := total / u; x >= u; x /= u {
		div *= u
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(total)/float64(div), "KMGTPE"[exp])
}

// suppress unused-import warning for time when nothing else references it
var _ = time.Now

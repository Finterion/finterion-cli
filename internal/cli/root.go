package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/ui"
	"github.com/spf13/cobra"
)

// BuildInfo is filled in by the main package from -ldflags.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// NewRootCommand constructs the top-level `finterion` cobra command.
func NewRootCommand(bi BuildInfo) *cobra.Command {
	var (
		profileFlag string
		outputFlag  string
		noColor     bool
		verbosity   int
		apiURL      string
	)

	root := &cobra.Command{
		Use:           "finterion",
		Short:         "Finterion platform CLI",
		Long:          `finterion is the command-line interface for the Finterion trading platform.`,
		SilenceUsage:  true,
		SilenceErrors: false,
		Version:       fmt.Sprintf("%s (commit %s, built %s)", bi.Version, bi.Commit, bi.Date),
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			ui.Configure(ui.Options{
				NoColor:   noColor || os.Getenv("NO_COLOR") != "",
				Verbosity: verbosity,
				Output:    outputFlag,
				Stdout:    cmd.OutOrStdout(),
				Stderr:    cmd.ErrOrStderr(),
			})

			cfg, err := config.Load(config.LoadOptions{
				ProfileOverride: profileFlag,
				APIURLOverride:  apiURL,
				OutputOverride:  outputFlag,
			})
			if err != nil {
				return ExitWrap(ExitDataErr, err, "load config")
			}
			ctx := config.WithConfig(cmd.Context(), cfg)
			ctx = withBuildInfo(ctx, bi)
			cmd.SetContext(ctx)
			return nil
		},
	}

	pf := root.PersistentFlags()
	pf.StringVar(&profileFlag, "profile", "", `Use a named profile (default "default").`)
	pf.StringVar(&outputFlag, "output", "", "Output format: text|json")
	pf.BoolVar(&noColor, "no-color", false, "Disable ANSI colour output")
	pf.CountVarP(&verbosity, "verbose", "v", "Verbose logging (repeatable: -v, -vv, -vvv)")
	pf.StringVar(&apiURL, "api-url", "", "Override the API base URL (development)")

	root.AddCommand(
		newLoginCommand(),
		newLogoutCommand(),
		newWhoamiCommand(),
		newBacktestCommand(),
		newConfigCommand(),
		newProfilesCommand(),
	)

	return root
}

// silence write to the void.
type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

var _ io.Writer = discard{}

package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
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
			cfg, err := config.Load(config.LoadOptions{
				ProfileOverride: profileFlag,
				APIURLOverride:  apiURL,
				OutputOverride:  outputFlag,
			})
			if err != nil {
				return ExitWrap(ExitDataErr, err, "load config")
			}
			ui.Configure(ui.Options{
				NoColor:   noColor || os.Getenv("NO_COLOR") != "",
				Verbosity: verbosity,
				Output:    cfg.Output,
				Stdout:    cmd.OutOrStdout(),
				Stderr:    cmd.ErrOrStderr(),
			})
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
		newOrganizationCommand(),
		newBacktestCommand(),
		newResearchCommand(),
		newConfigCommand(),
		newProfilesCommand(),
	)

	defaultHelp := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if cmd == root {
			color := false
			width := 0
			if out, ok := cmd.OutOrStdout().(*os.File); ok && term.IsTerminal(int(out.Fd())) {
				color = !noColor && os.Getenv("NO_COLOR") == "" &&
					os.Getenv("TERM") != "dumb"
				columns, _, err := term.GetSize(int(out.Fd()))
				if err != nil {
					cmd.PrintErrf("Warning: cannot read terminal size; using an 80-column help layout: %v\n", err)
				} else {
					width = columns
				}
			}
			description := cmd.Long
			cmd.Long = helpBannerForWidth(color, width) + "\n\n" + description
			defer func() { cmd.Long = description }()
		}
		defaultHelp(cmd, args)
	})

	return root
}

// silence write to the void.
type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

var _ io.Writer = discard{}

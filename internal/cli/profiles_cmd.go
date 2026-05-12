package cli

import (
	"fmt"
	"sort"

	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/ui"
	"github.com/spf13/cobra"
)

func newProfilesCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "profiles",
		Short: "Manage named profiles (prod / staging / local)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.FromContext(cmd.Context())
			names := make([]string, 0, len(cfg.File.Profiles))
			for n := range cfg.File.Profiles {
				names = append(names, n)
			}
			sort.Strings(names)
			ui.Emit(map[string]any{
				"current":  cfg.File.CurrentProfile,
				"profiles": cfg.File.Profiles,
			}, func() {
				if len(names) == 0 {
					fmt.Fprintln(ui.Stdout(), "(no profiles defined yet — run `finterion login`)")
					return
				}
				for _, n := range names {
					marker := " "
					if n == cfg.File.CurrentProfile {
						marker = "*"
					}
					p := cfg.File.Profiles[n]
					fmt.Fprintf(ui.Stdout(), "%s %-12s %s\n", marker, n, p.APIURL)
				}
			})
			return nil
		},
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "use <name>",
			Short: "Switch the active profile",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := config.FromContext(cmd.Context())
				if _, ok := cfg.File.Profiles[args[0]]; !ok {
					return Exitf(ExitUsage, "no profile named %q", args[0])
				}
				cfg.File.CurrentProfile = args[0]
				if err := cfg.Save(); err != nil {
					return ExitWrap(ExitDataErr, err, "save config")
				}
				ui.Successf("Switched to profile %q.", args[0])
				return nil
			},
		},
	)
	return cmd
}

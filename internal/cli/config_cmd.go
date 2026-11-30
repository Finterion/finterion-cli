package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/ui"
	"github.com/spf13/cobra"
)

func newConfigCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect and modify CLI configuration",
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "get <key>",
			Short: "Print one config value",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := config.FromContext(cmd.Context())
				v, ok := readConfigKey(cfg, args[0])
				if !ok {
					return Exitf(ExitUsage, "unknown key %q", args[0])
				}
				fmt.Fprintln(ui.Stdout(), v)
				return nil
			},
		},
		&cobra.Command{
			Use:   "set <key> <value>",
			Short: "Set one config value (writes config.yaml)",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg := config.FromContext(cmd.Context())
				if err := writeConfigKey(cfg, args[0], args[1]); err != nil {
					return Exitf(ExitUsage, "%v", err)
				}
				if err := cfg.Save(); err != nil {
					return ExitWrap(ExitDataErr, err, "save config")
				}
				ui.Successf("Set %s.", args[0])
				return nil
			},
		},
		&cobra.Command{
			Use:   "list",
			Short: "Print all known keys for the current profile",
			RunE: func(cmd *cobra.Command, _ []string) error {
				cfg := config.FromContext(cmd.Context())
				rows := allConfigKeys(cfg)
				keys := make([]string, 0, len(rows))
				for k := range rows {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				ui.Emit(rows, func() {
					for _, k := range keys {
						fmt.Fprintf(ui.Stdout(), "%s = %s\n", k, rows[k])
					}
				})
				return nil
			},
		},
	)
	return cmd
}

func readConfigKey(cfg *config.Config, key string) (string, bool) {
	switch strings.ToLower(key) {
	case "profile", "current_profile":
		return cfg.ProfileName, true
	case "api_url":
		return cfg.Profile.APIURL, true
	case "email":
		return cfg.Profile.Email, true
	case "org_id":
		return fmt.Sprint(cfg.Profile.OrgID), true
	case "org_name":
		return cfg.Profile.OrgName, true
	case "user_id":
		return fmt.Sprint(cfg.Profile.UserID), true
	case "output":
		return cfg.Output, true
	}
	return "", false
}

func writeConfigKey(cfg *config.Config, key, value string) error {
	p := cfg.Profile
	switch strings.ToLower(key) {
	case "api_url":
		p.APIURL = value
	case "email":
		p.Email = value
	default:
		return fmt.Errorf("key %q is not settable via `config set`", key)
	}
	cfg.SetProfile(cfg.ProfileName, p, false)
	return nil
}

func allConfigKeys(cfg *config.Config) map[string]string {
	return map[string]string{
		"profile":  cfg.ProfileName,
		"api_url":  cfg.Profile.APIURL,
		"email":    cfg.Profile.Email,
		"org_id":   fmt.Sprint(cfg.Profile.OrgID),
		"org_name": cfg.Profile.OrgName,
		"user_id":  fmt.Sprint(cfg.Profile.UserID),
		"output":   cfg.Output,
	}
}

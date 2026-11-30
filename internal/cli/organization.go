package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/finterion/cli/internal/api"
	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newOrganizationCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "organization",
		Aliases: []string{"org", "organizations"},
		Short:   "List and select your organizations",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List organizations you belong to",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.FromContext(cmd.Context())
			me, organizations, err := availableOrganizations(cmd, cfg)
			if err != nil {
				return err
			}
			current := int64(0)
			if cfg.Profile.UserID == me.UserID {
				for _, org := range organizations {
					if org.ID == cfg.Profile.OrgID {
						current = org.ID
					}
				}
			}
			if ui.JSON() {
				return ui.EmitJSON(struct {
					Organizations []api.Organization `json:"organizations"`
					CurrentID     int64              `json:"current_organization_id"`
				}{organizations, current})
			}
			if len(organizations) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "You do not belong to any organizations. Create or join one on the website.")
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "  %-10s %-24s %s\n", "ID", "NAME", "TITLE")
			for _, org := range organizations {
				marker := " "
				if org.ID == current {
					marker = "*"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s %-10d %-24s %s\n", marker, org.ID, org.Name, org.Title)
			}
			if cfg.Profile.OrgID != 0 && current == 0 {
				fmt.Fprintln(cmd.ErrOrStderr(), "Warning: the saved organization is not available for this account. Run `finterion organization select`.")
			}
			return nil
		},
	}, &cobra.Command{
		Use:     "select [id-or-name]",
		Aliases: []string{"use"},
		Short:   "Select the active organization for this profile",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.FromContext(cmd.Context())
			me, organizations, err := availableOrganizations(cmd, cfg)
			if err != nil {
				return err
			}
			selector := ""
			if len(args) > 0 {
				selector = args[0]
			}
			current := int64(0)
			if cfg.Profile.UserID == me.UserID {
				current = cfg.Profile.OrgID
			}
			org, err := chooseOrganization(bufio.NewReader(cmd.InOrStdin()), cmd.ErrOrStderr(), organizations, selector, current, terminalInput(cmd.InOrStdin()) && !ui.JSON())
			if err != nil {
				return ExitWrap(ExitUsage, err, "select organization")
			}
			if org == nil {
				return Exitf(ExitNoPerm, "no organization memberships; create or join an organization on the website")
			}
			profile := cfg.Profile
			profile.UserID, profile.Email = me.UserID, me.Email
			profile.OrgID, profile.OrgName = org.ID, org.Name
			cfg.SetProfile(cfg.ProfileName, profile, false)
			if err := cfg.Save(); err != nil {
				return ExitWrap(ExitDataErr, err, "save organization")
			}
			if ui.JSON() {
				return ui.EmitJSON(org)
			}
			ui.Successf("Selected organization %s (%d) for profile %q.", org.Name, org.ID, cfg.ProfileName)
			return nil
		},
	})
	return cmd
}

func availableOrganizations(cmd *cobra.Command, cfg *config.Config) (*api.Me, []api.Organization, error) {
	client, err := authedClient(cmd.Context(), cfg)
	if err != nil {
		return nil, nil, err
	}
	me, err := client.GetMe(cmd.Context())
	if err != nil {
		return nil, nil, mapAPIError(err, "load account")
	}
	organizations, err := client.OrganizationsFor(cmd.Context(), me)
	if err != nil {
		return nil, nil, mapAPIError(err, "list organizations")
	}
	return me, organizations, nil
}

func chooseOrganization(reader *bufio.Reader, out io.Writer, organizations []api.Organization, selector string, current int64, interactive bool) (*api.Organization, error) {
	if selector != "" {
		id, idErr := strconv.ParseInt(selector, 10, 64)
		var matches []api.Organization
		for _, org := range organizations {
			if (idErr == nil && org.ID == id) || (idErr != nil && strings.EqualFold(org.Name, selector)) {
				matches = append(matches, org)
			}
		}
		if len(matches) != 1 {
			return nil, fmt.Errorf("organization %q is not an unambiguous membership; run `finterion organization list` and use its ID", selector)
		}
		return &matches[0], nil
	}
	if len(organizations) == 0 {
		return nil, nil
	}
	if len(organizations) == 1 {
		return &organizations[0], nil
	}
	if !interactive {
		return nil, fmt.Errorf("multiple organizations available; pass --organization <id-or-name> to login or run `finterion organization select <id-or-name>`")
	}
	options := make([]string, len(organizations))
	defaultIndex := -1
	for i, org := range organizations {
		options[i] = fmt.Sprintf("%s (%d)", org.Name, org.ID)
		if org.Title != "" {
			options[i] += " - " + org.Title
		}
		if org.ID == current {
			defaultIndex = i
		}
	}
	index, err := promptOption(reader, out, "Choose an organization", options, defaultIndex)
	if err != nil {
		return nil, err
	}
	return &organizations[index], nil
}

func terminalInput(reader io.Reader) bool {
	file, ok := reader.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

func promptOption(reader *bufio.Reader, out io.Writer, label string, options []string, defaultIndex int) (int, error) {
	for i, option := range options {
		fmt.Fprintf(out, "  %d. %s\n", i+1, option)
	}
	for {
		fmt.Fprintf(out, "? %s", label)
		if defaultIndex >= 0 {
			fmt.Fprintf(out, " [%d]", defaultIndex+1)
		}
		fmt.Fprint(out, ": ")
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		if errors.Is(err, io.EOF) && line == "" {
			return 0, fmt.Errorf("selection cancelled: input closed")
		}
		answer := strings.TrimSpace(line)
		if answer == "" && defaultIndex >= 0 {
			return defaultIndex, nil
		}
		value, parseErr := strconv.Atoi(answer)
		if parseErr == nil && value >= 1 && value <= len(options) {
			return value - 1, nil
		}
		if errors.Is(err, io.EOF) {
			return 0, fmt.Errorf("invalid selection")
		}
		fmt.Fprintf(out, "Enter a number between 1 and %d.\n", len(options))
	}
}

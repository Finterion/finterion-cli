package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/finterion/cli/internal/api"
	"github.com/finterion/cli/internal/auth"
	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/ui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newLoginCommand() *cobra.Command {
	return newLoginCommandWithDependencies(openLoginBrowser, func(cfg *config.Config, token string) (bool, error) {
		return auth.NewStore(cfg.Dir()).Save(cfg.ProfileName, token)
	})
}

func newLoginCommandWithDependencies(open func(context.Context, string) error, saveToken func(*config.Config, string) (bool, error)) *cobra.Command {
	var tokenStdin, browser, pat, noOpen bool
	var organization string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Sign in through your browser or with a personal access token",
		Long: `Sign in, choose an organization, and save credentials for the current profile.

Use --browser for website approval or --pat to paste a personal access token.
An interactive login without flags offers both methods. FINTERION_TOKEN can
provide a PAT, or use --token-stdin for automation. For multiple memberships,
non-interactive login requires --organization <id-or-name>.

Browser login can be completed on another device with --browser --no-open.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cfg := config.FromContext(ctx)
			reader := bufio.NewReader(cmd.InOrStdin())
			interactive := terminalInput(cmd.InOrStdin()) && !ui.JSON()
			useBrowser := browser || noOpen
			if !useBrowser && !pat && !tokenStdin && config.EnvToken() == "" {
				if !interactive {
					return Exitf(ExitUsage, "choose --browser, --token-stdin, or set FINTERION_TOKEN for non-interactive login")
				}
				method, err := promptOption(reader, cmd.ErrOrStderr(), "How would you like to sign in", []string{"Sign in with a browser", "Paste a personal access token"}, 0)
				if err != nil {
					return ExitWrap(ExitUsage, err, "choose login method")
				}
				useBrowser = method == 0
			}
			client, err := newAPIClient(ctx, cfg, "")
			if err != nil {
				return ExitWrap(ExitDataErr, err, "build api client")
			}
			var token string
			if useBrowser {
				token, err = browserLogin(cmd, client, noOpen, open)
			} else {
				token, err = readToken(cmd.InOrStdin(), tokenStdin)
			}
			if err != nil {
				var exitErr *ExitError
				if errors.As(err, &exitErr) {
					return err
				}
				return ExitWrap(ExitUsage, err, "read token")
			}
			if err := auth.ValidateFormat(token); err != nil {
				return Exitf(ExitUsage, "%v", err)
			}
			client.SetToken(token)
			me, err := client.GetMe(ctx)
			if err != nil {
				if api.IsUnauthorized(err) {
					return Exitf(ExitNoPerm, "token rejected by %s (%v)", cfg.Profile.APIURL, auth.Redact(err.Error()))
				}
				return ExitWrap(ExitUnavailable, err, "verify token")
			}

			organizations, err := client.OrganizationsFor(ctx, me)
			if err != nil {
				return mapAPIError(err, "list organizations")
			}
			current := int64(0)
			if cfg.Profile.UserID == me.UserID {
				current = cfg.Profile.OrgID
			}
			org, err := chooseOrganization(reader, cmd.ErrOrStderr(), organizations, organization, current, interactive && !tokenStdin)
			if err != nil {
				return ExitWrap(ExitUsage, err, "select organization")
			}
			usedKeyring, err := saveToken(cfg, token)
			if err != nil {
				return ExitWrap(ExitDataErr, err, "save token")
			}

			profile := config.Profile{
				APIURL: cfg.Profile.APIURL,
				UserID: me.UserID,
				Email:  me.Email,
			}
			if org != nil {
				profile.OrgID, profile.OrgName = org.ID, org.Name
			}
			cfg.SetProfile(cfg.ProfileName, profile, true)
			if err := cfg.Save(); err != nil {
				return ExitWrap(ExitDataErr, err, "save config")
			}

			if !usedKeyring {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: no OS keyring available; token saved in %s/credentials (mode 0600).\n", cfg.Dir())
			}
			if useBrowser && config.EnvToken() != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "Warning: FINTERION_TOKEN still overrides saved credentials. Unset it to use this browser login.")
			}
			if org == nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "You do not belong to any organizations. Create or join one on the website, then run `finterion organization select`.")
			}
			if ui.JSON() {
				return ui.EmitJSON(struct {
					UserID       int64             `json:"user_id"`
					Email        string            `json:"email"`
					Organization *api.Organization `json:"organization"`
					Profile      string            `json:"profile"`
				}{me.UserID, me.Email, org, cfg.ProfileName})
			}
			identity := me.Email
			if identity == "" {
				identity = me.Username
			}
			if identity == "" {
				identity = fmt.Sprintf("user %d", me.UserID)
			}
			ui.Successf("Signed in as %s.", identity)
			if org != nil {
				ui.Successf("Selected organization %s (%d).", org.Name, org.ID)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&tokenStdin, "token-stdin", false, "Read the token from stdin instead of prompting")
	cmd.Flags().BoolVar(&browser, "browser", false, "Sign in by approving this CLI in your browser")
	cmd.Flags().BoolVar(&pat, "pat", false, "Sign in with a personal access token")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "Print the browser login URL without opening it")
	cmd.Flags().StringVar(&organization, "organization", "", "Select a member organization by ID or name")
	cmd.MarkFlagsMutuallyExclusive("browser", "pat", "token-stdin")
	cmd.MarkFlagsMutuallyExclusive("no-open", "pat")
	cmd.MarkFlagsMutuallyExclusive("no-open", "token-stdin")
	return cmd
}

func newLogoutCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove stored credentials for the current profile",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.FromContext(cmd.Context())
			store := auth.NewStore(cfg.Dir())
			if err := store.Delete(cfg.ProfileName); err != nil && !errors.Is(err, os.ErrNotExist) {
				return ExitWrap(ExitDataErr, err, "delete token")
			}
			ui.Successf("Removed credentials for profile %q.", cfg.ProfileName)
			ui.Warnf("This does not revoke the token on the server. Use the web UI or `finterion tokens revoke` (Phase 1.1).")
			return nil
		},
	}
}

func newWhoamiCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the authenticated user",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cfg := config.FromContext(ctx)

			token, err := resolveToken(cfg)
			if err != nil {
				return err
			}
			client, err := newAPIClient(ctx, cfg, token)
			if err != nil {
				return ExitWrap(ExitDataErr, err, "build api client")
			}
			me, err := client.GetMe(ctx)
			if err != nil {
				if api.IsUnauthorized(err) {
					return Exitf(ExitNoPerm, "token rejected — run `finterion login`")
				}
				return ExitWrap(ExitUnavailable, err, "call /web/me")
			}

			current := int64(0)
			if cfg.Profile.UserID == me.UserID {
				for _, org := range me.Organizations {
					if org.ID == cfg.Profile.OrgID {
						current = org.ID
					}
				}
			}
			if ui.JSON() {
				return ui.EmitJSON(struct {
					*api.Me
					CurrentID int64  `json:"current_organization_id"`
					Profile   string `json:"profile"`
				}{me, current, cfg.ProfileName})
			}
			fmt.Fprintf(ui.Stdout(), "user_id: %d\nemail:   %s\norg_id:  %d\nprofile: %s\napi_url: %s\n",
				me.UserID, me.Email, current, cfg.ProfileName, cfg.Profile.APIURL)
			return nil
		},
	}
}

// --- shared helpers ---

func readToken(stdin io.Reader, fromStdin bool) (string, error) {
	if fromStdin {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	if t := config.EnvToken(); t != "" {
		return t, nil
	}

	fmt.Fprint(ui.Stderr(), "? Paste your personal access token: ")
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(ui.Stderr())
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(b)), nil
	}
	// Non-tty: line-read.
	r := bufio.NewReader(stdin)
	line, err := r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func resolveToken(cfg *config.Config) (string, error) {
	store := auth.NewStore(cfg.Dir())
	res, err := store.Load(cfg.ProfileName)
	if err != nil {
		return "", Exitf(ExitNoPerm,
			"no credentials for profile %q — run `finterion login` (or set FINTERION_TOKEN)",
			cfg.ProfileName)
	}
	return res.Token, nil
}

func newAPIClient(ctx context.Context, cfg *config.Config, token string) (*api.Client, error) {
	bi := MustBuildInfo(ctx)
	return api.New(api.Options{
		BaseURL:   cfg.Profile.APIURL,
		Token:     token,
		UserAgent: fmt.Sprintf("finterion-cli/%s (%s/%s)", bi.Version, runtimeOS(), runtimeArch()),
	})
}

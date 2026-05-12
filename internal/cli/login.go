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
	var tokenStdin bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate with a personal access token",
		Long: `Validate a Finterion personal access token (PAT) and store it
securely for subsequent commands.

By default the token is read interactively with terminal echo disabled.
For scripting, pipe a token in:

    echo $FTN_TOKEN | finterion login --token-stdin
`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cfg := config.FromContext(ctx)

			token, err := readToken(cmd.InOrStdin(), tokenStdin)
			if err != nil {
				return Exitf(ExitUsage, "%v", err)
			}
			if err := auth.ValidateFormat(token); err != nil {
				return Exitf(ExitUsage, "%v", err)
			}

			client, err := newAPIClient(ctx, cfg, token)
			if err != nil {
				return ExitWrap(ExitDataErr, err, "build api client")
			}

			me, err := client.GetMe(ctx)
			if err != nil {
				if api.IsUnauthorized(err) {
					return Exitf(ExitNoPerm, "token rejected by %s (%v)", cfg.Profile.APIURL, auth.Redact(err.Error()))
				}
				return ExitWrap(ExitUnavailable, err, "verify token")
			}

			store := auth.NewStore(cfg.Dir())
			usedKeyring, err := store.Save(cfg.ProfileName, token)
			if err != nil {
				return ExitWrap(ExitDataErr, err, "save token")
			}

			// Persist the resolved profile (api url + identity).
			cfg.SetProfile(cfg.ProfileName, config.Profile{
				APIURL: cfg.Profile.APIURL,
				UserID: me.UserID,
				Email:  me.Email,
				OrgID:  me.OrgID,
			}, true)
			if err := cfg.Save(); err != nil {
				return ExitWrap(ExitDataErr, err, "save config")
			}

			ui.Successf("Token verified — signed in as %s (org: %d).", me.Email, me.OrgID)
			if usedKeyring {
				ui.Successf("Saved to keyring.")
			} else {
				ui.Warnf("No OS keyring available; token written to %s/credentials (mode 0600).", cfg.Dir())
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&tokenStdin, "token-stdin", false, "Read the token from stdin instead of prompting")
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
				return ExitWrap(ExitUnavailable, err, "call /v1/me")
			}

			ui.Emit(me, func() {
				fmt.Fprintf(ui.Stdout(), "user_id: %d\nemail:   %s\norg_id:  %d\nprofile: %s\napi_url: %s\n",
					me.UserID, me.Email, me.OrgID, cfg.ProfileName, cfg.Profile.APIURL)
			})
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

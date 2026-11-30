package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"time"

	"github.com/finterion/cli/internal/api"
	"github.com/spf13/cobra"
)

func browserLogin(cmd *cobra.Command, client *api.Client, noOpen bool, open func(context.Context, string) error) (string, error) {
	authorization, err := client.StartDeviceAuthorization(cmd.Context())
	if err != nil {
		return "", mapAPIError(err, "start browser login")
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Open %s\nVerification code: %s\nApprove only if the website shows this code and your intended account.\n",
		authorization.VerificationURIComplete, authorization.UserCode)
	if !noOpen {
		if err := open(cmd.Context(), authorization.VerificationURIComplete); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "Could not open a browser: %v\nOpen the URL above manually to continue.\n", err)
		}
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "Waiting for browser approval...")
	return waitForDeviceToken(cmd.Context(), client, authorization)
}

func waitForDeviceToken(ctx context.Context, client *api.Client, authorization *api.DeviceAuthorization) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(authorization.ExpiresIn)*time.Second)
	defer cancel()
	interval := time.Duration(authorization.Interval) * time.Second
	for {
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ExitWrap(ExitTempFail, ctx.Err(), "browser login cancelled or expired; run `finterion login --browser` again")
		case <-timer.C:
		}
		token, err := client.PollDeviceToken(ctx, authorization.DeviceCode)
		if err == nil {
			return token.AccessToken, nil
		}
		var apiErr *api.APIError
		if !errors.As(err, &apiErr) {
			return "", ExitWrap(ExitUnavailable, err, "poll browser login")
		}
		switch apiErr.OAuthError {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5 * time.Second
		case "access_denied":
			return "", Exitf(ExitNoPerm, "browser login was denied")
		case "expired_token", "invalid_grant":
			return "", Exitf(ExitNoPerm, "browser login expired or was already used; start a new login")
		default:
			return "", Exitf(ExitUnavailable, "browser login failed (HTTP %d); start a new login", apiErr.Status)
		}
	}
}

func openLoginBrowser(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.CommandContext(ctx, "open", url)
	case "windows":
		command = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url)
	default:
		command = exec.CommandContext(ctx, "xdg-open", url)
	}
	return command.Run()
}

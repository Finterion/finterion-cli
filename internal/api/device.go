package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

type DeviceAuthorization struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type DeviceToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

func (c *Client) StartDeviceAuthorization(ctx context.Context) (*DeviceAuthorization, error) {
	var out DeviceAuthorization
	if err := c.Do(ctx, http.MethodPost, "/web/cli/auth/device", struct{}{}, &out); err != nil {
		return nil, err
	}
	if out.DeviceCode == "" || out.UserCode == "" || out.ExpiresIn <= 0 || out.ExpiresIn > 3600 || out.Interval < 1 || out.Interval > out.ExpiresIn {
		return nil, fmt.Errorf("invalid device authorization response")
	}
	for _, ch := range out.UserCode {
		if !(ch >= 'A' && ch <= 'Z') && !(ch >= '0' && ch <= '9') && ch != '-' {
			return nil, fmt.Errorf("invalid browser verification code")
		}
	}
	base, err := url.Parse(out.VerificationURI)
	if err != nil || !validVerificationURL(base) {
		return nil, fmt.Errorf("invalid browser verification URL")
	}
	complete, err := url.Parse(out.VerificationURIComplete)
	if err != nil || !validVerificationURL(complete) || complete.Scheme != base.Scheme || complete.Host != base.Host || complete.Path != base.Path || complete.Query().Get("user_code") != out.UserCode {
		return nil, fmt.Errorf("invalid complete browser verification URL")
	}
	return &out, nil
}

func validVerificationURL(u *url.URL) bool {
	if u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))
}

func (c *Client) PollDeviceToken(ctx context.Context, deviceCode string) (*DeviceToken, error) {
	var out DeviceToken
	err := c.Do(ctx, http.MethodPost, "/web/cli/auth/token", map[string]string{"device_code": deviceCode}, &out)
	if err != nil {
		return nil, err
	}
	if out.AccessToken == "" || out.TokenType != "Bearer" {
		return nil, fmt.Errorf("invalid device token response")
	}
	return &out, nil
}

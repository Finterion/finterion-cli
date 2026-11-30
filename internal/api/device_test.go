package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeviceAuthorizationValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*DeviceAuthorization)
		valid  bool
	}{
		{name: "valid", valid: true},
		{name: "empty secret", change: func(a *DeviceAuthorization) { a.DeviceCode = "" }},
		{name: "zero interval", change: func(a *DeviceAuthorization) { a.Interval = 0 }},
		{name: "expired", change: func(a *DeviceAuthorization) { a.ExpiresIn = 0 }},
		{name: "terminal control", change: func(a *DeviceAuthorization) { a.UserCode = "\x1b[2J" }},
		{name: "unsafe scheme", change: func(a *DeviceAuthorization) { a.VerificationURIComplete = "file:///tmp/code" }},
		{name: "different origin", change: func(a *DeviceAuthorization) {
			a.VerificationURIComplete = "https://other.example.test/cli/authorize?user_code=ABCD-EFGH"
		}},
		{name: "wrong code", change: func(a *DeviceAuthorization) {
			a.VerificationURIComplete = "https://app.example.test/cli/authorize?user_code=WRONG"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			authorization := DeviceAuthorization{
				DeviceCode: "test-secret", UserCode: "ABCD-EFGH",
				VerificationURI:         "https://app.example.test/cli/authorize",
				VerificationURIComplete: "https://app.example.test/cli/authorize?user_code=ABCD-EFGH",
				ExpiresIn:               600, Interval: 5,
			}
			if tc.change != nil {
				tc.change(&authorization)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/web/cli/auth/device" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "" {
					t.Error("device initiation must use the public endpoint without a saved token")
				}
				json.NewEncoder(w).Encode(authorization)
			}))
			defer server.Close()
			client, err := New(Options{BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.StartDeviceAuthorization(context.Background())
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
}

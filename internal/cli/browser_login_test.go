package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/finterion/cli/internal/api"
)

func TestDevicePollingCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("cancelled login must not poll")
	}))
	defer server.Close()
	client, err := api.New(api.Options{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, err := waitForDeviceToken(ctx, client, &api.DeviceAuthorization{DeviceCode: "test", Interval: 5, ExpiresIn: 600}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation not propagated: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("cancelled login did not stop promptly")
	}
}

func TestDevicePollingStopsOnRejection(t *testing.T) {
	for _, code := range []string{"access_denied", "expired_token", "invalid_grant"} {
		t.Run(code, func(t *testing.T) {
			polls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				polls++
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprintf(w, `{"error":%q}`, code)
			}))
			defer server.Close()
			client, err := api.New(api.Options{BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}

			_, err = waitForDeviceToken(context.Background(), client, &api.DeviceAuthorization{DeviceCode: "test", Interval: 1, ExpiresIn: 60})
			var exitErr *ExitError
			if !errors.As(err, &exitErr) || exitErr.Code != ExitNoPerm || polls != 1 {
				t.Fatalf("device rejection not handled: %v, polls=%d", err, polls)
			}
		})
	}
}

func TestDevicePollingSlowDownHonorsCancellation(t *testing.T) {
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		polls++
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"slow_down"}`)
	}))
	defer server.Close()
	client, err := api.New(api.Options{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	_, err = waitForDeviceToken(ctx, client, &api.DeviceAuthorization{DeviceCode: "test", Interval: 1, ExpiresIn: 60})
	if !errors.Is(err, context.DeadlineExceeded) || polls != 1 {
		t.Fatalf("slow_down was ignored or cancellation was lost: polls=%d, error=%v", polls, err)
	}
}

package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIdentityAndMemberOrganizations(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("User-Agent") != "test-cli" || r.Header.Get("X-Request-Id") == "" {
			t.Error("missing authentication or request metadata")
		}
		switch r.URL.Path {
		case "/web/me":
			fmt.Fprint(w, `{"user_id":7,"email":"user@example.test","organizations":[{"id":12,"permissions":["read"]},{"id":34,"permissions":[]}]}`)
		case "/web/me/organizations/12":
			fmt.Fprint(w, `{"id":12,"name":"alpha","title":"Alpha team"}`)
		case "/web/me/organizations/34":
			fmt.Fprint(w, `{"id":34,"name":"beta","title":"Beta team"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := New(Options{BaseURL: server.URL, Token: "test-token", UserAgent: "test-cli"})
	if err != nil {
		t.Fatal(err)
	}
	me, err := client.GetMe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	orgs, err := client.OrganizationsFor(context.Background(), me)
	if err != nil {
		t.Fatal(err)
	}
	if len(orgs) != 2 || orgs[0].ID != 12 || orgs[0].Name != "alpha" || len(orgs[0].Permissions) != 1 || orgs[1].ID != 34 {
		t.Fatalf("unexpected memberships: %+v", orgs)
	}
}

func TestClientPreservesQueryAndBasePath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/prefix/web/organizations" || r.URL.Query().Get("user") != "7" || r.URL.Query().Get("name") != "a b" {
			t.Errorf("incorrect request URL %s", r.URL)
		}
		fmt.Fprint(w, `{}`)
	}))
	defer server.Close()
	client, err := New(Options{BaseURL: server.URL + "/prefix"})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Do(context.Background(), http.MethodGet, "/web/organizations?user=7&name=a+b", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestClientRejectsRedirectsAndEmptyIdentity(t *testing.T) {
	for _, mode := range []string{"redirect", "empty", "missing-id"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/web/me" {
					t.Error("client followed redirect")
				}
				switch mode {
				case "redirect":
					http.Redirect(w, r, "/other", http.StatusFound)
				case "missing-id":
					fmt.Fprint(w, `{}`)
				}
			}))
			defer server.Close()
			client, err := New(Options{BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.GetMe(context.Background()); err == nil {
				t.Fatal("invalid identity response was accepted")
			}
		})
	}
}

func TestOrganizationResponseMustMatchMembership(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":99,"name":"not-a-member"}`)
	}))
	defer server.Close()
	client, err := New(Options{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.OrganizationsFor(context.Background(), &Me{Organizations: []OrganizationMembership{{ID: 12}}}); err == nil {
		t.Fatal("accepted organization outside the requested membership")
	}
}

func TestDeviceErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/web/cli/auth/token" || r.Method != http.MethodPost {
			t.Errorf("incorrect polling request %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"authorization_pending"}`)
	}))
	defer server.Close()
	client, err := New(Options{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.PollDeviceToken(context.Background(), "test-device-code")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.OAuthError != "authorization_pending" {
		t.Fatalf("device error not decoded: %v", err)
	}
}

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/finterion/cli/internal/api"
	"github.com/finterion/cli/internal/config"
	"github.com/spf13/cobra"
)

const testPAT = "ftn_pat_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func configureLoginTest(t *testing.T, apiURL string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FINTERION_CONFIG_DIR", dir)
	t.Setenv("FINTERION_API_URL", apiURL)
	t.Setenv("FINTERION_PROFILE", "default")
	t.Setenv("FINTERION_OUTPUT", "")
	t.Setenv("FINTERION_TOKEN", "")
	t.Setenv("NO_COLOR", "1")
	return dir
}

func testAccountHandler(t *testing.T, memberships []api.OrganizationMembership) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testPAT {
			t.Error("account request did not use the login token")
		}
		switch r.URL.Path {
		case "/web/me":
			json.NewEncoder(w).Encode(api.Me{UserID: 7, Email: "user@example.test", Organizations: memberships})
		case "/web/me/organizations/12":
			fmt.Fprint(w, `{"id":12,"name":"alpha","title":"Alpha team"}`)
		case "/web/me/organizations/34":
			fmt.Fprint(w, `{"id":34,"name":"beta","title":"Beta team"}`)
		default:
			t.Errorf("unexpected account request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}
}

func testLoginRoot(t *testing.T, saved *int) *cobra.Command {
	t.Helper()
	root := NewRootCommand(BuildInfo{Version: "test"})
	for _, command := range root.Commands() {
		if command.Name() == "login" {
			root.RemoveCommand(command)
		}
	}
	root.AddCommand(newLoginCommandWithDependencies(func(context.Context, string) error {
		t.Error("unexpected browser launch")
		return nil
	}, func(_ *config.Config, token string) (bool, error) {
		if token != testPAT {
			t.Error("unexpected saved credential")
		}
		(*saved)++
		return true, nil
	}))
	return root
}

func TestPATLoginSelectsAndPersistsOrganization(t *testing.T) {
	server := httptest.NewServer(testAccountHandler(t, []api.OrganizationMembership{{ID: 12}, {ID: 34}}))
	defer server.Close()
	dir := configureLoginTest(t, server.URL)
	t.Setenv("FINTERION_OUTPUT", "json")
	saved := 0
	root := testLoginRoot(t, &saved)
	var out, stderr bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(testPAT + "\n"))
	root.SetArgs([]string{"login", "--token-stdin", "--organization", "beta"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if saved != 1 {
		t.Fatalf("credentials saved %d times", saved)
	}
	var result struct {
		Organization api.Organization `json:"organization"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Organization.ID != 34 {
		t.Fatalf("incorrect JSON login output: %s (%v)", out.String(), err)
	}
	if strings.Contains(out.String()+stderr.String(), testPAT) {
		t.Fatal("login exposed the token")
	}
	cfg, err := config.Load(config.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profile.UserID != 7 || cfg.Profile.OrgID != 34 || cfg.Profile.OrgName != "beta" {
		t.Fatalf("incorrect saved profile: %+v", cfg.Profile)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil || bytes.Contains(data, []byte(testPAT)) {
		t.Fatal("profile missing or contains credentials")
	}
}

func TestLoginRejectsUnselectedOrInaccessibleOrganization(t *testing.T) {
	for _, selector := range []string{"", "99", "unknown"} {
		t.Run(selector, func(t *testing.T) {
			server := httptest.NewServer(testAccountHandler(t, []api.OrganizationMembership{{ID: 12}, {ID: 34}}))
			defer server.Close()
			dir := configureLoginTest(t, server.URL)
			saved := 0
			root := testLoginRoot(t, &saved)
			var output bytes.Buffer
			root.SetOut(&output)
			root.SetErr(&output)
			root.SetIn(strings.NewReader(testPAT))
			args := []string{"login", "--token-stdin"}
			if selector != "" {
				args = append(args, "--organization", selector)
			}
			root.SetArgs(args)
			if err := root.Execute(); err == nil {
				t.Fatal("login accepted ambiguous or unauthorized organization")
			}
			if saved != 0 {
				t.Fatal("failed selection saved credentials")
			}
			if _, err := os.Stat(filepath.Join(dir, "config.yaml")); !os.IsNotExist(err) {
				t.Fatal("failed login changed profile")
			}
		})
	}
}

func TestLoginWithOneOrNoMemberships(t *testing.T) {
	for _, memberships := range [][]api.OrganizationMembership{nil, {{ID: 12}}} {
		server := httptest.NewServer(testAccountHandler(t, memberships))
		func() {
			defer server.Close()
			configureLoginTest(t, server.URL)
			previous, err := config.Load(config.LoadOptions{})
			if err != nil {
				t.Fatal(err)
			}
			previous.SetProfile("default", config.Profile{APIURL: server.URL, UserID: 99, OrgID: 99, OrgName: "previous-account"}, true)
			if err := previous.Save(); err != nil {
				t.Fatal(err)
			}
			saved := 0
			root := testLoginRoot(t, &saved)
			var out, stderr bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&stderr)
			root.SetIn(strings.NewReader(testPAT))
			root.SetArgs([]string{"login", "--token-stdin"})
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(config.LoadOptions{})
			if err != nil {
				t.Fatal(err)
			}
			expected := int64(0)
			if len(memberships) == 1 {
				expected = 12
			}
			if saved != 1 || cfg.Profile.UserID != 7 || cfg.Profile.OrgID != expected || (expected == 0 && cfg.Profile.OrgName != "") {
				t.Fatal("incorrect single/empty membership behavior")
			}
			if expected == 0 && !strings.Contains(stderr.String(), "Create or join") {
				t.Fatal("missing guidance for an account without organizations")
			}
		}()
	}
}

func TestBrowserLoginCompletesSameSetup(t *testing.T) {
	account := testAccountHandler(t, []api.OrganizationMembership{{ID: 12}})
	polls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/web/cli/auth/device":
			if r.Header.Get("Authorization") != "" {
				t.Error("browser authorization used an existing token")
			}
			fmt.Fprint(w, `{"device_code":"secret-device-code","user_code":"ABCD-EFGH","verification_uri":"https://app.example.test/cli/authorize","verification_uri_complete":"https://app.example.test/cli/authorize?user_code=ABCD-EFGH","expires_in":60,"interval":1}`)
		case "/web/cli/auth/token":
			var request map[string]string
			json.NewDecoder(r.Body).Decode(&request)
			if request["device_code"] != "secret-device-code" {
				t.Error("poll missing device secret")
			}
			polls++
			if polls == 1 {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"authorization_pending"}`)
				return
			}
			json.NewEncoder(w).Encode(api.DeviceToken{AccessToken: testPAT, TokenType: "Bearer", ExpiresIn: 2592000})
		default:
			account(w, r)
		}
	}))
	defer server.Close()
	configureLoginTest(t, server.URL)
	saved := 0
	root := testLoginRoot(t, &saved)
	var out, stderr bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetArgs([]string{"login", "--browser", "--no-open", "--output", "json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if polls != 2 || saved != 1 {
		t.Fatal("browser login did not poll and persist once")
	}
	if !strings.Contains(stderr.String(), "ABCD-EFGH") || strings.Contains(stderr.String()+out.String(), "secret-device-code") || strings.Contains(stderr.String()+out.String(), testPAT) {
		t.Fatal("browser instructions missing code or exposed a secret")
	}
	cfg, err := config.Load(config.LoadOptions{})
	if err != nil || cfg.Profile.OrgID != 12 {
		t.Fatal("browser login did not select the sole organization")
	}
}

func TestLoginFlagConflicts(t *testing.T) {
	configureLoginTest(t, "https://api.example.test")
	for _, args := range [][]string{
		{"login", "--browser", "--token-stdin"},
		{"login", "--browser", "--pat"},
		{"login", "--no-open", "--pat"},
		{"login", "--no-open", "--token-stdin"},
	} {
		root := NewRootCommand(BuildInfo{})
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(args)
		if err := root.Execute(); err == nil {
			t.Fatalf("conflicting flags accepted: %v", args)
		}
	}
}

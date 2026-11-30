package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/finterion/cli/internal/api"
	"github.com/finterion/cli/internal/config"
)

func TestOrganizationListingAndSelection(t *testing.T) {
	server := httptest.NewServer(testAccountHandler(t, []api.OrganizationMembership{{ID: 12}, {ID: 34}}))
	defer server.Close()
	configureLoginTest(t, server.URL)
	t.Setenv("FINTERION_TOKEN", testPAT)
	cfg, err := config.Load(config.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cfg.SetProfile("default", config.Profile{APIURL: server.URL, UserID: 7, OrgID: 12}, true)
	cfg.SetProfile("staging", config.Profile{APIURL: "https://staging.example.test", UserID: 9, OrgID: 99}, false)
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"org", "list", "--output", "json"},
		{"organization", "select", "beta", "--output", "json"},
		{"organizations", "list", "--output", "json"},
		{"whoami", "--output", "json"},
	} {
		root := NewRootCommand(BuildInfo{})
		var out, stderr bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&stderr)
		root.SetArgs(args)
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		var response map[string]json.RawMessage
		if err := json.Unmarshal(out.Bytes(), &response); err != nil {
			t.Fatalf("invalid JSON output: %s", out.String())
		}
		if args[0] == "org" && string(response["current_organization_id"]) != "12" {
			t.Fatal("list did not identify the previous selection")
		}
		if (args[0] == "organizations" || args[0] == "whoami") && string(response["current_organization_id"]) != "34" {
			t.Fatal("selected organization not reflected in list/whoami")
		}
	}
	cfg, err = config.Load(config.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profile.OrgID != 34 || cfg.Profile.OrgName != "beta" || cfg.File.Profiles["staging"].OrgID != 99 {
		t.Fatal("selection did not persist or changed another profile")
	}
}

func TestOrganizationSelectionFailurePreservesProfile(t *testing.T) {
	server := httptest.NewServer(testAccountHandler(t, []api.OrganizationMembership{{ID: 12}, {ID: 34}}))
	defer server.Close()
	configureLoginTest(t, server.URL)
	t.Setenv("FINTERION_TOKEN", testPAT)
	cfg, err := config.Load(config.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cfg.SetProfile("default", config.Profile{APIURL: server.URL, UserID: 7, OrgID: 12}, true)
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	root := NewRootCommand(BuildInfo{})
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"org", "select", "999"})
	if err := root.Execute(); err == nil {
		t.Fatal("selected a non-member organization")
	}
	cfg, err = config.Load(config.LoadOptions{})
	if err != nil || cfg.Profile.OrgID != 12 {
		t.Fatal("failed selection changed saved organization")
	}
}

func TestOrganizationPicker(t *testing.T) {
	organizations := []api.Organization{{ID: 12, Name: "alpha"}, {ID: 34, Name: "beta"}}
	for _, tc := range []struct {
		name        string
		input       string
		selector    string
		current     int64
		interactive bool
		want        int64
	}{
		{name: "numeric id", selector: "34", want: 34},
		{name: "name", selector: "ALPHA", want: 12},
		{name: "interactive", input: "2\n", interactive: true, want: 34},
		{name: "retry invalid", input: "oops\n0\n3\n1\n", interactive: true, want: 12},
		{name: "keep current", input: "\n", current: 34, interactive: true, want: 34},
		{name: "stale current", input: "\n1\n", current: 99, interactive: true, want: 12},
		{name: "noninteractive needs selector"},
		{name: "invalid membership", selector: "99"},
		{name: "closed input", interactive: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			org, err := chooseOrganization(bufio.NewReader(strings.NewReader(tc.input)), &out, organizations, tc.selector, tc.current, tc.interactive)
			if tc.want == 0 {
				if err == nil {
					t.Fatal("invalid selection succeeded")
				}
			} else if err != nil || org == nil || org.ID != tc.want {
				t.Fatalf("incorrect selection: %v, %v", org, err)
			}
		})
	}
}

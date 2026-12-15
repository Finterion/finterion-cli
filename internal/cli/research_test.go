package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/finterion/cli/internal/config"
)

func executeResearch(args ...string) (string, error) {
	root := NewRootCommand(BuildInfo{Version: "test"})
	var out, stderr bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"research", "experiment"}, args...))
	err := root.Execute()
	return out.String(), err
}

func selectResearchOrganization(t *testing.T, apiURL string) {
	t.Helper()
	configureLoginTest(t, apiURL)
	t.Setenv("FINTERION_TOKEN", testPAT)
	cfg, err := config.Load(config.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cfg.SetProfile("default", config.Profile{APIURL: apiURL, OrgID: 12}, true)
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
}

func TestExperimentInitIsOfflineAndNeverOverwrites(t *testing.T) {
	configureLoginTest(t, "http://localhost:7070")
	file := filepath.Join(t.TempDir(), "experiment.json")
	if _, err := executeResearch("init", "--file", file); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readExperiment(file); err != nil {
		t.Fatalf("generated template is not readable: %v", err)
	}
	if _, err := executeResearch("init", "--file", file); err == nil {
		t.Fatal("init overwrote an existing experiment")
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("init changed the existing file")
	}
}

func TestExperimentValidateCreateAndPaginatedList(t *testing.T) {
	id := strings.Repeat("a", 64)
	base := "/web/v1/organizations/12/research/"
	estimates, creates, pages := 0, 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testPAT {
			t.Error("request did not use the CLI PAT")
		}
		switch {
		case r.URL.Path == base+"estimate" && r.Method == http.MethodPost:
			estimates++
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 3 ||
				string(body["batch_size"]) != "64" || string(body["include_variants"]) != "true" {
				t.Error("invalid server compiler request")
			}
			fmt.Fprint(w, `{"candidateCount":"3","batch":{"totalBatches":"1"},"variants":[]}`)
		case r.URL.Path == base+"signal-research-configurations" && r.Method == http.MethodPost:
			creates++
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil ||
				body["definition"] == nil || body["creation_id"] != nil || body["snapshots"] != nil {
				t.Error("create must send a saved definition, not start a run or randomize retry identity")
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"id":%q,"revision":%q,"name":"Example","candidate_count":"3"}`, id, id)
		case r.URL.Path == base+"workspace" && r.Method == http.MethodGet:
			pages++
			if r.URL.Query().Get("prefix") != "configurations/" || r.URL.Query().Get("limit") != "2" {
				t.Error("listing did not constrain the experiment prefix and page size")
			}
			if pages == 1 {
				fmt.Fprintf(w, `{"items":[{"path":"configurations/%s/definition.json.gz"}],"next_token":"next+/="}`, id)
			} else {
				if r.URL.Query().Get("token") != "next+/=" {
					t.Error("opaque page token was changed")
				}
				fmt.Fprint(w, `{"items":[],"next_token":null}`)
			}
		case r.URL.Path == base+"signal-research-configurations/"+id && r.Method == http.MethodGet:
			fmt.Fprintf(w, `{"schema_version":2,"id":%q,"organization_id":12,"name":"Example","candidate_count":"3"}`, id)
		default:
			t.Errorf("unexpected request (execution must never start): %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	selectResearchOrganization(t, server.URL)
	file := filepath.Join(t.TempDir(), "experiment.json")
	if _, err := executeResearch("init", "--file", file); err != nil {
		t.Fatal(err)
	}
	output, err := executeResearch("validate", "--file", file, "--output", "json")
	if err != nil || !strings.Contains(output, `"candidateCount": "3"`) {
		t.Fatalf("validation failed: %s %v", output, err)
	}
	output, err = executeResearch("create", "--file", file, "--website-url", "https://app.example.test", "--output", "json")
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		ID       string `json:"id"`
		Revision string `json:"revision"`
		URL      string `json:"url"`
	}
	if err := json.Unmarshal([]byte(output), &created); err != nil || created.ID != id ||
		created.Revision != id || created.URL != "https://app.example.test/developer-dashboard/12/research/signal-research/experiments/"+id {
		t.Fatalf("invalid create output: %s %v", output, err)
	}
	for _, token := range []string{"", "next+/="} {
		args := []string{"list", "--limit", "2", "--output", "json"}
		if token != "" {
			args = append(args, "--page-token", token)
		}
		output, err = executeResearch(args...)
		if err != nil || !json.Valid([]byte(output)) {
			t.Fatalf("invalid list output: %s %v", output, err)
		}
		if token == "" && !strings.Contains(output, `"next_token": "next+/="`) {
			t.Fatal("next page token missing")
		}
		if token != "" && !strings.Contains(output, `"items": []`) {
			t.Fatal("empty page was not represented as an array")
		}
	}
	if estimates != 1 || creates != 1 || pages != 2 {
		t.Fatalf("unexpected requests: estimates=%d creates=%d pages=%d", estimates, creates, pages)
	}
}

func TestExperimentInvalidFilesAndServerErrorsAreExplicit(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error_message":"Unsupported research definition"}`)
	}))
	defer server.Close()
	selectResearchOrganization(t, server.URL)
	file := filepath.Join(t.TempDir(), "experiment.json")
	for _, content := range []string{
		`null`, `{}`, `{"name":"Example","definition":{}} {}`,
		`{"name":"Example","definition":{},"unknown":true}`,
		`{"name":"Example","definition":{},"algorithm_id":-1}`,
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := executeResearch("validate", "--file", file); err == nil {
			t.Fatalf("invalid input succeeded: %s", content)
		}
	}
	if requests != 0 {
		t.Fatal("invalid files reached the API")
	}
	if err := os.WriteFile(file, []byte(`{"name":"Example","definition":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := executeResearch("validate", "--file", file); err == nil ||
		!strings.Contains(err.Error(), "Unsupported research definition") {
		t.Fatalf("compiler rejection was hidden: %v", err)
	}
	if _, err := executeResearch("list", "--limit", "101"); err == nil {
		t.Fatal("oversized page was accepted")
	}
}

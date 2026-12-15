package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExperimentResponsesRejectIncompleteOrCrossOrganizationData(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, scenario := range []string{"creation", "estimate", "missing-page", "cross-organization", "repeated-page"} {
		t.Run(scenario, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/workspace") {
					if scenario == "missing-page" {
						fmt.Fprint(w, `{}`)
					} else if scenario == "repeated-page" {
						fmt.Fprint(w, `{"items":[],"next_token":"same"}`)
					} else {
						fmt.Fprintf(w, `{"items":[{"path":"configurations/%s/definition.json.gz"}],"next_token":null}`, id)
					}
				} else if scenario == "cross-organization" {
					fmt.Fprintf(w, `{"schema_version":2,"id":%q,"organization_id":13,"name":"Other tenant"}`, id)
				} else {
					fmt.Fprint(w, `{}`)
				}
			}))
			defer server.Close()
			client, err := New(Options{BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "creation":
				_, err = client.CreateExperiment(context.Background(), 12, ExperimentInput{Definition: json.RawMessage(`{}`)})
			case "estimate":
				_, err = client.EstimateExperiment(context.Background(), 12, ExperimentInput{Definition: json.RawMessage(`{}`)})
			default:
				_, err = client.ListExperiments(context.Background(), 12, 20, "same")
			}
			if err == nil {
				t.Fatal("invalid server response was accepted")
			}
		})
	}
}

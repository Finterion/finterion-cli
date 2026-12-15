package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/finterion/cli/internal/api"
	"github.com/finterion/cli/internal/config"
	"github.com/finterion/cli/internal/ui"
	"github.com/spf13/cobra"
)

func newResearchCommand() *cobra.Command {
	research := &cobra.Command{Use: "research", Short: "Manage Signal Research"}
	experiments := &cobra.Command{Use: "experiment", Short: "Create and list signal experiments without starting compute"}
	research.AddCommand(experiments)
	for _, operation := range []string{"init", "validate", "create"} {
		operation := operation
		var file, website string
		command := &cobra.Command{
			Use: operation, Args: cobra.NoArgs,
			Short: map[string]string{
				"init":     "Write an editable JSON experiment template (never overwrites)",
				"validate": "Compile the definition on the server and estimate candidates/batches",
				"create":   "Save an experiment without starting a research run",
			}[operation],
			RunE: func(cmd *cobra.Command, _ []string) error {
				if strings.TrimSpace(file) == "" {
					return Exitf(ExitUsage, "--file is required")
				}
				if operation == "init" {
					return writeExperimentTemplate(cmd, file)
				}
				input, err := readExperiment(file)
				if err != nil {
					return ExitWrap(ExitDataErr, err, "read experiment")
				}
				cfg := config.FromContext(cmd.Context())
				if cfg.Profile.OrgID <= 0 {
					return Exitf(ExitUsage, "select an organization with `finterion organization select`")
				}
				var link string
				if operation == "create" {
					link, err = experimentWebsite(cfg.Profile.APIURL, website, cfg.Profile.OrgID)
					if err != nil {
						return ExitWrap(ExitUsage, err, "choose experiment website")
					}
				}
				client, err := authedClient(cmd.Context(), cfg)
				if err != nil {
					return err
				}
				if operation == "validate" {
					result, err := client.EstimateExperiment(cmd.Context(), cfg.Profile.OrgID, input)
					if err != nil {
						return mapAPIError(err, "validate experiment definition")
					}
					if ui.JSON() {
						return ui.EmitJSON(result)
					}
					var estimate api.ExperimentEstimate
					if err := json.Unmarshal(result, &estimate); err != nil {
						return ExitWrap(ExitDataErr, err, "read experiment estimate")
					}
					_, err = fmt.Fprintf(cmd.OutOrStdout(), "Definition valid: %s candidates, %s batches (first decision timeframe).\nNo experiment was saved or run started.\n",
						estimate.CandidateCount, estimate.Batch.TotalBatches)
					return err
				}
				result, err := client.CreateExperiment(cmd.Context(), cfg.Profile.OrgID, input)
				if err != nil {
					return mapAPIError(err, "create experiment")
				}
				link += result.ID
				if ui.JSON() {
					return ui.EmitJSON(struct {
						*api.Experiment
						URL string `json:"url"`
					}{result, link})
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Experiment saved (no run started).\nID: %s\nRevision: %s\n%s\n",
					result.ID, result.Revision, link)
				return err
			},
		}
		command.Flags().StringVar(&file, "file", "", "Experiment JSON file")
		if operation == "create" {
			command.Flags().StringVar(&website, "website-url", "", "Website origin for a custom API environment")
		}
		experiments.AddCommand(command)
	}
	var limit int
	var token string
	list := &cobra.Command{
		Use: "list", Short: "List one page of saved experiments", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := config.FromContext(cmd.Context())
			if cfg.Profile.OrgID <= 0 {
				return Exitf(ExitUsage, "select an organization with `finterion organization select`")
			}
			if limit < 1 || limit > 100 {
				return Exitf(ExitUsage, "--limit must be 1-100")
			}
			client, err := authedClient(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			page, err := client.ListExperiments(cmd.Context(), cfg.Profile.OrgID, limit, token)
			if err != nil {
				return mapAPIError(err, "list experiments")
			}
			if ui.JSON() {
				return ui.EmitJSON(page)
			}
			for _, experiment := range page.Items {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", experiment.ID, experiment.Name, experiment.Revision); err != nil {
					return err
				}
			}
			if len(page.Items) == 0 {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "No experiments on this page."); err != nil {
					return err
				}
			}
			if page.NextToken != nil {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Next page token (pass with --page-token): %s\n", *page.NextToken)
			}
			return err
		},
	}
	list.Flags().IntVar(&limit, "limit", 20, "Workspace page size (1-100)")
	list.Flags().StringVar(&token, "page-token", "", "Opaque next_token from the previous page")
	experiments.AddCommand(list)
	return research
}

func readExperiment(path string) (api.ExperimentInput, error) {
	var input api.ExperimentInput
	file, err := os.Open(path)
	if err != nil {
		return input, err
	}
	defer file.Close()
	const maximum = 64 << 20
	data, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil {
		return input, err
	}
	if len(data) > maximum {
		return input, fmt.Errorf("experiment file exceeds 64 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return input, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return input, fmt.Errorf("experiment file must contain one JSON object")
	}
	nameLength := utf8.RuneCountInString(strings.TrimSpace(input.Name))
	if nameLength < 1 || nameLength > 120 || len(input.Definition) == 0 || bytes.Equal(input.Definition, []byte("null")) {
		return input, fmt.Errorf("experiment needs a name of 1-120 characters and a definition")
	}
	if input.AlgorithmID != nil && (*input.AlgorithmID < 1 || *input.AlgorithmID > 2147483647) {
		return input, fmt.Errorf("algorithm_id must be a positive 32-bit integer or null")
	}
	return input, nil
}

func writeExperimentTemplate(cmd *cobra.Command, path string) error {
	input := api.ExperimentInput{
		Name: "My signal experiment", Description: "Describe your hypothesis.",
		Definition: json.RawMessage(`{
  "version": 2, "name": "My signal experiment", "emission": "edge",
  "dataset": {"asset": "BTC/EUR", "market": "Finterion", "decision_timeframes": ["1h"]},
  "date_ranges": [{"name": "Research window", "start": "2025-01-01", "end": "2025-01-31"}],
  "indicators": {"z": {"type": "z_score", "timeframe": "1h", "parameters": {"period": {"values": [10, 20, 30]}}}},
  "conditions": {"oversold": {"indicator": "z", "output": "zscore", "comparison": "le", "threshold": -2}},
  "evaluation": {"mode": "proximity_only", "signal_card": "long_entry"},
  "signal_models": {"primary": {"required": ["oversold"]}}
}`),
	}
	data, err := json.MarshalIndent(input, "", "  ")
	if err != nil {
		return ExitWrap(ExitDataErr, err, "encode experiment template")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return ExitWrap(ExitDataErr, err, "create template (existing files are never overwritten)")
	}
	_, writeErr := file.Write(append(data, '\n'))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return ExitWrap(ExitDataErr, err, "write experiment template")
	}
	if ui.JSON() {
		return ui.EmitJSON(map[string]string{"file": path})
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Created %s. Edit the asset, dates, indicators and conditions, then validate it.\n", path)
	return err
}

func experimentWebsite(apiURL, website string, organizationID int64) (string, error) {
	if website == "" {
		base, err := url.Parse(apiURL)
		if err != nil {
			return "", err
		}
		switch base.Hostname() {
		case "api.finterion.com":
			website = "https://finterion.com"
		case "localhost", "127.0.0.1", "::1":
			website = "http://localhost:3000"
		default:
			return "", fmt.Errorf("pass --website-url for this API environment")
		}
	}
	base, err := url.Parse(website)
	if err != nil {
		return "", err
	}
	local := base.Hostname() == "localhost" || base.Hostname() == "127.0.0.1" || base.Hostname() == "::1"
	if base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" ||
		(base.Path != "" && base.Path != "/") || (base.Scheme != "https" && !(base.Scheme == "http" && local)) ||
		strings.ContainsAny(website, "\\\r\n\t") {
		return "", fmt.Errorf("--website-url must be an HTTPS origin (HTTP allowed only on loopback)")
	}
	base.Path = fmt.Sprintf("/developer-dashboard/%d/research/signal-research/experiments/", organizationID)
	return base.String(), nil
}

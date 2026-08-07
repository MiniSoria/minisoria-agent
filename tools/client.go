package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client calls the Research API. The agent has no direct database access.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	Logger     *slog.Logger
}

func NewClient(baseURL string, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		Logger: logger,
	}
}

type CallRecord struct {
	Tool          string
	DurationMS    int64
	ResultSummary string
	RawJSON       json.RawMessage
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("api %s returned %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.RawMessage(body), nil
}

func (c *Client) call(ctx context.Context, tool, path string, query url.Values) (CallRecord, json.RawMessage, error) {
	start := time.Now()
	raw, err := c.get(ctx, path, query)
	duration := time.Since(start).Milliseconds()
	summary := summarizeResult(tool, raw, err)
	c.Logger.Info("agent_tool_call",
		"tool", tool,
		"duration_ms", duration,
		"result_summary", summary,
	)
	rec := CallRecord{
		Tool:          tool,
		DurationMS:    duration,
		ResultSummary: summary,
		RawJSON:       raw,
	}
	return rec, raw, err
}

func summarizeResult(tool string, raw json.RawMessage, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	switch tool {
	case "search_companies":
		var out struct {
			Companies []json.RawMessage `json:"companies"`
		}
		if json.Unmarshal(raw, &out) == nil {
			return fmt.Sprintf("%d match(es)", len(out.Companies))
		}
	case "get_company":
		return "company loaded"
	case "get_metric", "get_metric_history":
		var out struct {
			Facts []json.RawMessage `json:"facts"`
		}
		if json.Unmarshal(raw, &out) == nil {
			return fmt.Sprintf("%d fact(s)", len(out.Facts))
		}
	case "search_sources":
		var out struct {
			Sources []json.RawMessage `json:"sources"`
		}
		if json.Unmarshal(raw, &out) == nil {
			return fmt.Sprintf("%d source(s)", len(out.Sources))
		}
	case "search_documents":
		var out struct {
			Documents []json.RawMessage `json:"documents"`
			Results   []json.RawMessage `json:"results"`
		}
		if json.Unmarshal(raw, &out) == nil {
			n := len(out.Documents)
			if len(out.Results) > n {
				n = len(out.Results)
			}
			return fmt.Sprintf("%d document(s)", n)
		}
	case "get_fact_evidence":
		return "evidence loaded"
	case "get_recent_changes":
		var out struct {
			Changes []json.RawMessage `json:"changes"`
		}
		if json.Unmarshal(raw, &out) == nil {
			return fmt.Sprintf("%d change(s)", len(out.Changes))
		}
	case "compare_companies":
		return "comparison ready"
	case "get_reconciliation_status":
		var out struct {
			Reconciliations []json.RawMessage `json:"reconciliations"`
		}
		if json.Unmarshal(raw, &out) == nil {
			return fmt.Sprintf("%d reconciliation(s)", len(out.Reconciliations))
		}
	}
	return "ok"
}

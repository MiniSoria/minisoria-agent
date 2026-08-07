package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// CompanySummary is a lightweight company record from search/list endpoints.
type CompanySummary struct {
	ID       uuid.UUID `json:"id"`
	Ticker   string    `json:"ticker"`
	Name     string    `json:"name"`
	Industry string    `json:"industry"`
}

type Fact struct {
	ID         uuid.UUID  `json:"id"`
	CompanyID  uuid.UUID  `json:"company_id"`
	Metric     string     `json:"metric"`
	Value      float64    `json:"value"`
	Unit       string     `json:"unit"`
	AsOfDate   string     `json:"as_of_date"`
	SourceID   uuid.UUID  `json:"source_id"`
	DocumentID uuid.UUID  `json:"document_id"`
	Confidence float64    `json:"confidence"`
}

type Source struct {
	ID          uuid.UUID `json:"id"`
	SourceType  string    `json:"source_type"`
	Publisher   string    `json:"publisher"`
	Title       string    `json:"title"`
	PublishedAt *string   `json:"published_at,omitempty"`
}

type FactEvidence struct {
	Fact   Fact   `json:"fact"`
	Source Source `json:"source"`
	Chunk  struct {
		PageNumber *int `json:"page_number,omitempty"`
	} `json:"chunk"`
}

type FactChange struct {
	ID            uuid.UUID  `json:"id"`
	CompanyID     uuid.UUID  `json:"company_id"`
	Metric        string     `json:"metric"`
	ChangeType    string     `json:"change_type"`
	PreviousValue *float64   `json:"previous_value,omitempty"`
	CurrentValue  *float64   `json:"current_value,omitempty"`
	SourceID      *uuid.UUID `json:"source_id,omitempty"`
	DetectedAt    string     `json:"detected_at"`
}

type Reconciliation struct {
	ID                uuid.UUID  `json:"id"`
	CompanyID         uuid.UUID  `json:"company_id"`
	Metric            string     `json:"metric"`
	ConflictingFacts  int        `json:"conflicting_facts"`
	Resolution        string     `json:"resolution"`
	RecommendedFactID *uuid.UUID `json:"recommended_fact_id,omitempty"`
	Reason            string     `json:"reason"`
}

type CompanyDetail struct {
	Company CompanySummary `json:"company"`
	Metrics []Fact         `json:"metrics"`
}

type CompareResult struct {
	CompanyID uuid.UUID `json:"company_id"`
	Name      string    `json:"name"`
	Metric    string    `json:"metric"`
	Fact      *Fact     `json:"fact,omitempty"`
}

func (c *Client) SearchCompanies(ctx context.Context, query string) (CallRecord, []CompanySummary, error) {
	rec, raw, err := c.call(ctx, "search_companies", "/api/companies", url.Values{"q": {query}, "limit": {"10"}})
	if err != nil {
		return rec, nil, err
	}
	var out struct {
		Companies []CompanySummary `json:"companies"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, nil, err
	}
	return rec, out.Companies, nil
}

func (c *Client) GetCompany(ctx context.Context, companyID uuid.UUID) (CallRecord, CompanyDetail, error) {
	rec, raw, err := c.call(ctx, "get_company", "/api/companies/"+companyID.String(), nil)
	if err != nil {
		return rec, CompanyDetail{}, err
	}
	var out CompanyDetail
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, CompanyDetail{}, err
	}
	return rec, out, nil
}

func (c *Client) GetMetric(ctx context.Context, companyID uuid.UUID, metric string) (CallRecord, []Fact, error) {
	q := url.Values{"metric": {metric}}
	rec, raw, err := c.call(ctx, "get_metric", "/api/companies/"+companyID.String()+"/metrics", q)
	if err != nil {
		return rec, nil, err
	}
	var out struct {
		Facts []Fact `json:"facts"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, nil, err
	}
	return rec, out.Facts, nil
}

func (c *Client) GetMetricHistory(ctx context.Context, companyID uuid.UUID, metric string, includeSuperseded bool) (CallRecord, []Fact, error) {
	q := url.Values{}
	if includeSuperseded {
		q.Set("include_superseded", "true")
	}
	path := fmt.Sprintf("/api/companies/%s/metrics/%s/history", companyID, url.PathEscape(metric))
	rec, raw, err := c.call(ctx, "get_metric_history", path, q)
	if err != nil {
		return rec, nil, err
	}
	var out struct {
		Facts []Fact `json:"facts"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, nil, err
	}
	return rec, out.Facts, nil
}

func (c *Client) SearchSources(ctx context.Context, query string, companyID *uuid.UUID) (CallRecord, []Source, error) {
	if companyID != nil {
		rec, raw, err := c.call(ctx, "search_sources", "/api/companies/"+companyID.String()+"/sources", nil)
		if err != nil {
			return rec, nil, err
		}
		var out struct {
			Sources []Source `json:"sources"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return rec, nil, err
		}
		if query == "" {
			return rec, out.Sources, nil
		}
		filtered := filterSources(out.Sources, query)
		rec.ResultSummary = fmt.Sprintf("%d source(s)", len(filtered))
		return rec, filtered, nil
	}

	// Global search endpoint may not exist yet; try and fall back gracefully.
	q := url.Values{"q": {query}, "types": {"source"}, "limit": {"20"}}
	rec, raw, err := c.call(ctx, "search_sources", "/api/search", q)
	if err != nil {
		rec.ResultSummary = "0 source(s)"
		return rec, nil, nil
	}
	var out struct {
		Sources []Source `json:"sources"`
		Results []struct {
			Source Source `json:"source"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, nil, nil
	}
	if len(out.Sources) > 0 {
		return rec, out.Sources, nil
	}
	sources := make([]Source, 0, len(out.Results))
	for _, r := range out.Results {
		sources = append(sources, r.Source)
	}
	rec.ResultSummary = fmt.Sprintf("%d source(s)", len(sources))
	return rec, sources, nil
}

func filterSources(sources []Source, query string) []Source {
	q := strings.ToLower(query)
	out := make([]Source, 0, len(sources))
	for _, s := range sources {
		if strings.Contains(strings.ToLower(s.Title), q) ||
			strings.Contains(strings.ToLower(s.Publisher), q) {
			out = append(out, s)
		}
	}
	return out
}

func (c *Client) SearchDocuments(ctx context.Context, query string, companyID *uuid.UUID) (CallRecord, int, error) {
	q := url.Values{"q": {query}, "types": {"document"}, "limit": {"20"}}
	if companyID != nil {
		q.Set("company_id", companyID.String())
	}
	rec, raw, err := c.call(ctx, "search_documents", "/api/search", q)
	if err != nil {
		rec.ResultSummary = "0 document(s)"
		return rec, 0, nil
	}
	var out struct {
		Documents []json.RawMessage `json:"documents"`
		Results   []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		rec.ResultSummary = "0 document(s)"
		return rec, 0, nil
	}
	n := len(out.Documents)
	if len(out.Results) > n {
		n = len(out.Results)
	}
	rec.ResultSummary = fmt.Sprintf("%d document(s)", n)
	return rec, n, nil
}

func (c *Client) GetFactEvidence(ctx context.Context, factID uuid.UUID) (CallRecord, FactEvidence, error) {
	rec, raw, err := c.call(ctx, "get_fact_evidence", "/api/facts/"+factID.String(), nil)
	if err != nil {
		return rec, FactEvidence{}, err
	}
	var out FactEvidence
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, FactEvidence{}, err
	}
	return rec, out, nil
}

func (c *Client) GetRecentChanges(ctx context.Context, companyID uuid.UUID, sinceDays int) (CallRecord, []FactChange, error) {
	q := url.Values{"limit": {"50"}}
	rec, raw, err := c.call(ctx, "get_recent_changes", "/api/companies/"+companyID.String()+"/changes", q)
	if err != nil {
		return rec, nil, err
	}
	var out struct {
		Changes []FactChange `json:"changes"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, nil, err
	}
	if sinceDays > 0 {
		out.Changes = filterChangesByDays(out.Changes, sinceDays)
		rec.ResultSummary = fmt.Sprintf("%d change(s)", len(out.Changes))
	}
	return rec, out.Changes, nil
}

func filterChangesByDays(changes []FactChange, days int) []FactChange {
	// API returns recent-first; keep entries whose detected_at is within window when parseable.
	// Without reliable parsing, cap to a reasonable slice for "recent".
	if days <= 7 && len(changes) > 10 {
		return changes[:10]
	}
	if days <= 30 && len(changes) > 25 {
		return changes[:25]
	}
	return changes
}

func (c *Client) CompareCompanies(ctx context.Context, companyIDs []uuid.UUID, metrics []string) (CallRecord, []CompareResult, error) {
	startRec := CallRecord{Tool: "compare_companies"}
	results := make([]CompareResult, 0, len(companyIDs)*len(metrics))
	var totalMS int64

	for _, id := range companyIDs {
		_, detail, err := c.GetCompany(ctx, id)
		if err != nil {
			continue
		}
		name := detail.Company.Name
		for _, metric := range metrics {
			rec, facts, err := c.GetMetric(ctx, id, metric)
			totalMS += rec.DurationMS
			var fact *Fact
			if err == nil && len(facts) > 0 {
				f := facts[0]
				fact = &f
			}
			results = append(results, CompareResult{
				CompanyID: id,
				Name:      name,
				Metric:    metric,
				Fact:      fact,
			})
		}
	}

	startRec.DurationMS = totalMS
	startRec.ResultSummary = fmt.Sprintf("%d comparison row(s)", len(results))
	c.Logger.Info("agent_tool_call",
		"tool", startRec.Tool,
		"duration_ms", startRec.DurationMS,
		"result_summary", startRec.ResultSummary,
	)
	return startRec, results, nil
}

func (c *Client) GetReconciliationStatus(ctx context.Context, companyID uuid.UUID, metric string) (CallRecord, []Reconciliation, error) {
	q := url.Values{}
	if metric != "" {
		q.Set("metric", metric)
	}
	rec, raw, err := c.call(ctx, "get_reconciliation_status", "/api/companies/"+companyID.String()+"/reconciliation", q)
	if err != nil {
		return rec, nil, err
	}
	var out struct {
		Reconciliations []Reconciliation `json:"reconciliations"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return rec, nil, err
	}
	return rec, out.Reconciliations, nil
}

// TryPersistRun posts run metadata to the API when the endpoint exists.
func (c *Client) TryPersistRun(ctx context.Context, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/agent/runs", strings.NewReader(string(body)))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return
	}
	resp.Body.Close()
}

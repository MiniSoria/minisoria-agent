package runner

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/minisoria/agent/tools"
	"github.com/minisoria/shared/domain"
)

// DeterministicResearchRouter maps natural-language questions to tool sequences
// without relying on MockLLM tool-calling behavior.
type DeterministicResearchRouter struct {
	Client *tools.Client
	Logger *slog.Logger
}

func NewDeterministicResearchRouter(client *tools.Client, logger *slog.Logger) *DeterministicResearchRouter {
	if logger == nil {
		logger = slog.Default()
	}
	return &DeterministicResearchRouter{Client: client, Logger: logger}
}

func (r *DeterministicResearchRouter) Answer(ctx context.Context, question string) QueryResponse {
	runID := uuid.New()
	trace := make([]TraceEntry, 0, 8)
	citations := make([]Citation, 0, 8)

	q := strings.ToLower(strings.TrimSpace(question))
	if q == "" {
		return QueryResponse{
			RunID:                runID.String(),
			Answer:               insufficientEvidenceMsg,
			Citations:            citations,
			Trace:                trace,
			InsufficientEvidence: true,
		}
	}

	companyQuery := extractCompanyQuery(question)
	metric := extractMetric(q)
	sinceDays := extractSinceDays(q)

	rec, companies, err := r.Client.SearchCompanies(ctx, companyQuery)
	trace = append(trace, toTrace(rec))
	if err != nil || len(companies) == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}
	company := companies[0]

	switch {
	case strings.Contains(q, "compare"):
		return r.answerCompare(ctx, runID, question, q, companies, metric, trace, citations)
	case strings.Contains(q, "conflict") || strings.Contains(q, "reconcil"):
		return r.answerReconciliation(ctx, runID, question, company, metric, trace, citations)
	case strings.Contains(q, "changed") || strings.Contains(q, "change") || sinceDays > 0:
		return r.answerChanges(ctx, runID, question, company, metric, sinceDays, trace, citations)
	case strings.Contains(q, "history") || strings.Contains(q, "over") || strings.Contains(q, "years") || strings.Contains(q, "year"):
		return r.answerHistory(ctx, runID, question, company, metric, trace, citations)
	default:
		return r.answerMetric(ctx, runID, question, company, metric, trace, citations)
	}
}

func (r *DeterministicResearchRouter) answerMetric(ctx context.Context, runID uuid.UUID, question string, company tools.CompanySummary, metric string, trace []TraceEntry, citations []Citation) QueryResponse {
	rec, facts, err := r.Client.GetMetric(ctx, company.ID, metric)
	trace = append(trace, toTrace(rec))
	if err != nil || len(facts) == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}
	fact := facts[0]
	evRec, ev, err := r.Client.GetFactEvidence(ctx, fact.ID)
	trace = append(trace, toTrace(evRec))
	title := company.Name + " " + metric
	page := ev.Chunk.PageNumber
	pub := ""
	if ev.Source.PublishedAt != nil {
		pub = *ev.Source.PublishedAt
	}
	if ev.Source.Title != "" {
		title = ev.Source.Title
	}
	citations = appendCitation(citations, fact.ID.String(), fact.SourceID.String(), fact.DocumentID.String(), title, page, pub)

	val := formatValue(fact.Value, fact.Unit)
	answer := fmt.Sprintf("%s (%s) current %s is %s [%d].", company.Name, company.Ticker, metric, val, lastCitationIndex(citations))
	answer, insufficient := ValidateCitations(answer, citations)
	return r.finish(runID, question, answer, citations, trace, insufficient)
}

func (r *DeterministicResearchRouter) answerHistory(ctx context.Context, runID uuid.UUID, question string, company tools.CompanySummary, metric string, trace []TraceEntry, citations []Citation) QueryResponse {
	rec, facts, err := r.Client.GetMetricHistory(ctx, company.ID, metric, false)
	trace = append(trace, toTrace(rec))
	if err != nil || len(facts) == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}

	srcRec, _, _ := r.Client.SearchSources(ctx, company.Name+" "+metric, &company.ID)
	trace = append(trace, toTrace(srcRec))

	parts := []string{fmt.Sprintf("Historical %s for %s (%s):", metric, company.Name, company.Ticker)}
	for _, fact := range facts {
		evRec, ev, err := r.Client.GetFactEvidence(ctx, fact.ID)
		trace = append(trace, toTrace(evRec))
		if err != nil {
			continue
		}
		title := ev.Source.Title
		page := ev.Chunk.PageNumber
		pub := ""
		if ev.Source.PublishedAt != nil {
			pub = *ev.Source.PublishedAt
		}
		citations = appendCitation(citations, fact.ID.String(), fact.SourceID.String(), fact.DocumentID.String(), title, page, pub)
		val := formatValue(fact.Value, fact.Unit)
		parts = append(parts, fmt.Sprintf("- As of %s: %s [%d]", fact.AsOfDate, val, lastCitationIndex(citations)))
	}

	if len(citations) == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}
	answer := strings.Join(parts, "\n")
	answer, insufficient := ValidateCitations(answer, citations)
	return r.finish(runID, question, answer, citations, trace, insufficient)
}

func (r *DeterministicResearchRouter) answerChanges(ctx context.Context, runID uuid.UUID, question string, company tools.CompanySummary, metric string, sinceDays int, trace []TraceEntry, citations []Citation) QueryResponse {
	if sinceDays <= 0 {
		sinceDays = 7
	}
	rec, changes, err := r.Client.GetRecentChanges(ctx, company.ID, sinceDays)
	trace = append(trace, toTrace(rec))
	if err != nil || len(changes) == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}

	parts := []string{fmt.Sprintf("Recent changes for %s (%s) in the last %d days:", company.Name, company.Ticker, sinceDays)}
	added := 0
	for _, ch := range changes {
		if metric != "" && ch.Metric != metric {
			continue
		}
		if ch.CurrentValue == nil {
			continue
		}
		sourceID := ""
		if ch.SourceID != nil {
			sourceID = ch.SourceID.String()
		}
		citations = appendCitation(citations, "", sourceID, "", ch.Metric+" change", nil, ch.DetectedAt)
		cur := formatValue(*ch.CurrentValue, "")
		idx := lastCitationIndex(citations)
		line := fmt.Sprintf("- %s (%s): now %s [%d]", ch.Metric, ch.ChangeType, cur, idx)
		if ch.PreviousValue != nil {
			prev := formatValue(*ch.PreviousValue, "")
			line = fmt.Sprintf("- %s (%s): %s → %s [%d]", ch.Metric, ch.ChangeType, prev, cur, idx)
		}
		parts = append(parts, line)
		added++
		if added >= 5 {
			break
		}
	}

	if added == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}
	answer := strings.Join(parts, "\n")
	answer, insufficient := ValidateCitations(answer, citations)
	return r.finish(runID, question, answer, citations, trace, insufficient)
}

func (r *DeterministicResearchRouter) answerReconciliation(ctx context.Context, runID uuid.UUID, question string, company tools.CompanySummary, metric string, trace []TraceEntry, citations []Citation) QueryResponse {
	if metric == "" {
		metric = domain.MetricRevenue
	}
	rec, items, err := r.Client.GetReconciliationStatus(ctx, company.ID, metric)
	trace = append(trace, toTrace(rec))
	if err != nil || len(items) == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}

	item := items[0]
	parts := []string{
		fmt.Sprintf("Reconciliation status for %s (%s) %s:", company.Name, company.Ticker, item.Metric),
		fmt.Sprintf("- Resolution: %s", item.Resolution),
		fmt.Sprintf("- Conflicting facts: %d", item.ConflictingFacts),
		fmt.Sprintf("- Reason: %s", item.Reason),
	}

	if item.RecommendedFactID != nil {
		evRec, ev, err := r.Client.GetFactEvidence(ctx, *item.RecommendedFactID)
		trace = append(trace, toTrace(evRec))
		if err == nil {
			title := ev.Source.Title
			page := ev.Chunk.PageNumber
			pub := ""
			if ev.Source.PublishedAt != nil {
				pub = *ev.Source.PublishedAt
			}
			citations = appendCitation(citations, ev.Fact.ID.String(), ev.Fact.SourceID.String(), ev.Fact.DocumentID.String(), title, page, pub)
			val := formatValue(ev.Fact.Value, ev.Fact.Unit)
			parts = append(parts, fmt.Sprintf("- Recommended value: %s [%d]", val, lastCitationIndex(citations)))
		}
	}

	if len(citations) == 0 {
		// Non-numeric summary is acceptable without citations.
		return r.finish(runID, question, strings.Join(parts, "\n"), citations, trace, false)
	}
	answer := strings.Join(parts, "\n")
	answer, insufficient := ValidateCitations(answer, citations)
	return r.finish(runID, question, answer, citations, trace, insufficient)
}

func (r *DeterministicResearchRouter) answerCompare(ctx context.Context, runID uuid.UUID, question string, q string, companies []tools.CompanySummary, metric string, trace []TraceEntry, citations []Citation) QueryResponse {
	if metric == "" {
		metric = domain.MetricRevenue
	}
	limit := 2
	if len(companies) < limit {
		limit = len(companies)
	}
	ids := make([]uuid.UUID, 0, limit)
	for i := 0; i < limit; i++ {
		ids = append(ids, companies[i].ID)
	}

	rec, rows, err := r.Client.CompareCompanies(ctx, ids, []string{metric})
	trace = append(trace, toTrace(rec))
	if err != nil || len(rows) == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}

	parts := []string{fmt.Sprintf("Comparison of %s:", metric)}
	found := 0
	for _, row := range rows {
		if row.Fact == nil {
			continue
		}
		evRec, ev, err := r.Client.GetFactEvidence(ctx, row.Fact.ID)
		trace = append(trace, toTrace(evRec))
		if err != nil {
			continue
		}
		title := ev.Source.Title
		page := ev.Chunk.PageNumber
		pub := ""
		if ev.Source.PublishedAt != nil {
			pub = *ev.Source.PublishedAt
		}
		citations = appendCitation(citations, row.Fact.ID.String(), row.Fact.SourceID.String(), row.Fact.DocumentID.String(), title, page, pub)
		val := formatValue(row.Fact.Value, row.Fact.Unit)
		parts = append(parts, fmt.Sprintf("- %s: %s [%d]", row.Name, val, lastCitationIndex(citations)))
		found++
	}

	if found == 0 {
		return r.finish(runID, question, insufficientEvidenceMsg, citations, trace, true)
	}
	answer := strings.Join(parts, "\n")
	answer, insufficient := ValidateCitations(answer, citations)
	return r.finish(runID, question, answer, citations, trace, insufficient)
}

func (r *DeterministicResearchRouter) finish(runID uuid.UUID, question, answer string, citations []Citation, trace []TraceEntry, insufficient bool) QueryResponse {
	resp := QueryResponse{
		RunID:                runID.String(),
		Answer:               answer,
		Citations:            citations,
		Trace:                trace,
		InsufficientEvidence: insufficient,
	}
	r.Client.TryPersistRun(context.Background(), AgentRunPayload{
		RunID:                runID,
		Question:             question,
		Answer:               answer,
		Citations:            citations,
		Trace:                trace,
		InsufficientEvidence: insufficient,
		Kind:                 "query",
	})
	return resp
}

func toTrace(rec tools.CallRecord) TraceEntry {
	return TraceEntry{
		Tool:          rec.Tool,
		DurationMS:    rec.DurationMS,
		ResultSummary: rec.ResultSummary,
	}
}

var sinceDaysPattern = regexp.MustCompile(`last\s+(\d+)\s+days?`)

func extractSinceDays(q string) int {
	m := sinceDaysPattern.FindStringSubmatch(q)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func extractMetric(q string) string {
	metrics := []string{
		domain.MetricRevenue,
		domain.MetricGrossMargin,
		domain.MetricOperatingIncome,
		domain.MetricRDExpense,
		domain.MetricCash,
		domain.MetricDebt,
		domain.MetricEmployees,
		domain.MetricMarketShare,
		domain.MetricRevenueGrowth,
	}
	for _, m := range metrics {
		if strings.Contains(q, strings.ReplaceAll(m, "_", " ")) || strings.Contains(q, m) {
			return m
		}
	}
	if strings.Contains(q, "revenue") {
		return domain.MetricRevenue
	}
	return domain.MetricRevenue
}

func extractCompanyQuery(question string) string {
	q := strings.TrimSpace(question)
	lower := strings.ToLower(q)

	// Prefer explicit fictional demo company keyword.
	if strings.Contains(lower, "acme") {
		return "Acme"
	}

	// Quoted company names: "Acme Therapeutics"
	if m := regexp.MustCompile(`"([^"]+)"`).FindStringSubmatch(q); len(m) > 1 {
		return m[1]
	}

	// Strip common question words and use remainder as search query.
	stop := []string{
		"how has", "how did", "what is", "what are", "what changed", "about",
		"compare", "conflict", "conflicting", "reconciliation", "revenue",
		"history", "over the last", "last", "days", "years", "year",
		"figures", "changed", "change", "the", "a", "an", "?",
	}
	cleaned := lower
	for _, s := range stop {
		cleaned = strings.ReplaceAll(cleaned, s, " ")
	}
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if cleaned != "" {
		return cleaned
	}
	return q
}


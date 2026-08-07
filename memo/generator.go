package memo

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/minisoria/agent/runner"
	"github.com/minisoria/agent/tools"
	"github.com/minisoria/shared/domain"
)

// Generator builds structured company memos using Research API tools only.
type Generator struct {
	Client *tools.Client
	Logger *slog.Logger
}

func NewGenerator(client *tools.Client, logger *slog.Logger) *Generator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Generator{Client: client, Logger: logger}
}

func (g *Generator) Generate(ctx context.Context, companyID uuid.UUID) runner.MemoResponse {
	runID := uuid.New()
	trace := make([]runner.TraceEntry, 0, 8)
	citations := make([]runner.Citation, 0, 8)
	sections := make([]runner.MemoSection, 0, 4)

	rec, detail, err := g.Client.GetCompany(ctx, companyID)
	trace = append(trace, toTrace(rec))
	if err != nil {
		return g.finish(runID, companyID, sections, citations, trace, true)
	}

	company := detail.Company
	overview := fmt.Sprintf("%s (%s) operates in %s.", company.Name, company.Ticker, company.Industry)
	sections = append(sections, runner.MemoSection{
		Title:   "Overview",
		Content: overview,
	})

	// Key metrics — revenue and cash when available.
	metricSections := []string{domain.MetricRevenue, domain.MetricCash}
	metricLines := make([]string, 0, 2)
	for _, metric := range metricSections {
		rec, facts, err := g.Client.GetMetric(ctx, companyID, metric)
		trace = append(trace, toTrace(rec))
		if err != nil || len(facts) == 0 {
			continue
		}
		fact := facts[0]
		evRec, ev, err := g.Client.GetFactEvidence(ctx, fact.ID)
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
		citations = appendMemoCitation(citations, fact.ID.String(), fact.SourceID.String(), fact.DocumentID.String(), title, page, pub)
		val := runnerFormatValue(fact.Value, fact.Unit)
		metricLines = append(metricLines, fmt.Sprintf("- %s: %s [%d]", metric, val, lastMemoCitationIndex(citations)))
	}

	if len(metricLines) > 0 {
		content := strings.Join(metricLines, "\n")
		if answer, insufficient := runner.ValidateCitations(content, citations); insufficient {
			return g.finish(runID, companyID, sections, citations, trace, true)
		} else {
			sections = append(sections, runner.MemoSection{Title: "Key Metrics", Content: answer})
		}
	}

	// Revenue history trend.
	rec, history, err := g.Client.GetMetricHistory(ctx, companyID, domain.MetricRevenue, false)
	trace = append(trace, toTrace(rec))
	if err == nil && len(history) >= 2 {
		oldest := history[len(history)-1]
		latest := history[0]
		evRec, ev, err := g.Client.GetFactEvidence(ctx, latest.ID)
		trace = append(trace, toTrace(evRec))
		if err == nil {
			title := ev.Source.Title
			page := ev.Chunk.PageNumber
			pub := ""
			if ev.Source.PublishedAt != nil {
				pub = *ev.Source.PublishedAt
			}
			citations = appendMemoCitation(citations, latest.ID.String(), latest.SourceID.String(), latest.DocumentID.String(), title, page, pub)
			latestVal := runnerFormatValue(latest.Value, latest.Unit)
			oldestVal := runnerFormatValue(oldest.Value, oldest.Unit)
			line := fmt.Sprintf("Revenue moved from %s to %s [%d].", oldestVal, latestVal, lastMemoCitationIndex(citations))
			if answer, insufficient := runner.ValidateCitations(line, citations); !insufficient {
				sections = append(sections, runner.MemoSection{Title: "Revenue Trend", Content: answer})
			}
		}
	}

	// Recent changes.
	rec, changes, err := g.Client.GetRecentChanges(ctx, companyID, 30)
	trace = append(trace, toTrace(rec))
	if err == nil && len(changes) > 0 {
		lines := make([]string, 0, 3)
		for i, ch := range changes {
			if i >= 3 {
				break
			}
			if ch.CurrentValue == nil {
				continue
			}
			sourceID := ""
			if ch.SourceID != nil {
				sourceID = ch.SourceID.String()
			}
			citations = appendMemoCitation(citations, "", sourceID, "", ch.Metric+" update", nil, ch.DetectedAt)
			cur := runnerFormatValue(*ch.CurrentValue, "")
			lines = append(lines, fmt.Sprintf("- %s (%s): %s [%d]", ch.Metric, ch.ChangeType, cur, lastMemoCitationIndex(citations)))
		}
		if len(lines) > 0 {
			content := strings.Join(lines, "\n")
			if answer, insufficient := runner.ValidateCitations(content, citations); !insufficient {
				sections = append(sections, runner.MemoSection{Title: "Recent Changes", Content: answer})
			}
		}
	}

	// Reconciliation flags.
	rec, recons, err := g.Client.GetReconciliationStatus(ctx, companyID, "")
	trace = append(trace, toTrace(rec))
	if err == nil && len(recons) > 0 {
		item := recons[0]
		line := fmt.Sprintf("%s has %d conflicting fact(s); resolution %s.", item.Metric, item.ConflictingFacts, item.Resolution)
		if item.RecommendedFactID != nil {
			evRec, ev, err := g.Client.GetFactEvidence(ctx, *item.RecommendedFactID)
			trace = append(trace, toTrace(evRec))
			if err == nil {
				title := ev.Source.Title
				page := ev.Chunk.PageNumber
				pub := ""
				if ev.Source.PublishedAt != nil {
					pub = *ev.Source.PublishedAt
				}
				citations = appendMemoCitation(citations, ev.Fact.ID.String(), ev.Fact.SourceID.String(), ev.Fact.DocumentID.String(), title, page, pub)
				val := runnerFormatValue(ev.Fact.Value, ev.Fact.Unit)
				line = fmt.Sprintf("%s has %d conflicting fact(s); recommended value %s [%d].", item.Metric, item.ConflictingFacts, val, lastMemoCitationIndex(citations))
			}
		}
		if answer, insufficient := runner.ValidateCitations(line, citations); !insufficient {
			sections = append(sections, runner.MemoSection{Title: "Data Quality", Content: answer})
		} else if !strings.Contains(line, "[") {
			sections = append(sections, runner.MemoSection{Title: "Data Quality", Content: line})
		}
	}

	if len(sections) <= 1 {
		return g.finish(runID, companyID, sections, citations, trace, true)
	}

	return g.finish(runID, companyID, sections, citations, trace, false)
}

func (g *Generator) finish(runID, companyID uuid.UUID, sections []runner.MemoSection, citations []runner.Citation, trace []runner.TraceEntry, insufficient bool) runner.MemoResponse {
	resp := runner.MemoResponse{
		RunID:                runID.String(),
		CompanyID:            companyID.String(),
		Sections:             sections,
		Citations:            citations,
		Trace:                trace,
		InsufficientEvidence: insufficient,
	}
	g.Client.TryPersistRun(context.Background(), runner.AgentRunPayload{
		RunID:                runID,
		CompanyID:            companyID.String(),
		Answer:               summarizeSections(sections),
		Citations:            citations,
		Trace:                trace,
		InsufficientEvidence: insufficient,
		Kind:                 "memo",
	})
	return resp
}

func summarizeSections(sections []runner.MemoSection) string {
	parts := make([]string, 0, len(sections))
	for _, s := range sections {
		parts = append(parts, s.Title+": "+s.Content)
	}
	return strings.Join(parts, "\n\n")
}

func toTrace(rec tools.CallRecord) runner.TraceEntry {
	return runner.TraceEntry{
		Tool:          rec.Tool,
		DurationMS:    rec.DurationMS,
		ResultSummary: rec.ResultSummary,
	}
}

func appendMemoCitation(citations []runner.Citation, factID, sourceID, documentID, title string, page *int, publishedAt string) []runner.Citation {
	idx := len(citations) + 1
	return append(citations, runner.Citation{
		Index:       idx,
		FactID:      factID,
		SourceID:    sourceID,
		DocumentID:  documentID,
		Title:       title,
		Page:        page,
		PublishedAt: publishedAt,
	})
}

func lastMemoCitationIndex(citations []runner.Citation) int {
	if len(citations) == 0 {
		return 0
	}
	return citations[len(citations)-1].Index
}

func runnerFormatValue(value float64, unit string) string {
	if unit == "USD" || unit == "usd" || unit == "$" {
		if value >= 1_000_000 {
			return fmt.Sprintf("$%.1fM", value/1_000_000)
		}
		return fmt.Sprintf("$%.0f", value)
	}
	if unit == "percent" || unit == "%" {
		return fmt.Sprintf("%.1f%%", value*100)
	}
	if unit != "" {
		return fmt.Sprintf("%.2f %s", value, unit)
	}
	return fmt.Sprintf("%.2f", value)
}

package memo_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/minisoria/agent/memo"
	"github.com/minisoria/agent/tools"
	"github.com/minisoria/shared/domain"
)

func TestMemoCitationsPresentForNumericClaims(t *testing.T) {
	companyID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	factID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	sourceID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	documentID := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/companies/"+companyID.String():
			json.NewEncoder(w).Encode(map[string]any{
				"company": map[string]any{
					"id": companyID, "ticker": "ACME", "name": "Acme Therapeutics", "industry": "Biotech",
				},
				"metrics": []any{},
			})
		case strings.HasSuffix(r.URL.Path, "/metrics"):
			json.NewEncoder(w).Encode(map[string]any{
				"facts": []map[string]any{{
					"id": factID, "company_id": companyID, "metric": domain.MetricRevenue,
					"value": 500000000, "unit": "USD", "as_of_date": "2026-03-01T00:00:00Z",
					"source_id": sourceID, "document_id": documentID,
				}},
			})
		case strings.Contains(r.URL.Path, "/history"):
			json.NewEncoder(w).Encode(map[string]any{"facts": []any{}})
		case r.URL.Path == "/api/companies/"+companyID.String()+"/changes":
			json.NewEncoder(w).Encode(map[string]any{"changes": []any{}})
		case r.URL.Path == "/api/companies/"+companyID.String()+"/reconciliation":
			json.NewEncoder(w).Encode(map[string]any{"reconciliations": []any{}})
		case r.URL.Path == "/api/facts/"+factID.String():
			json.NewEncoder(w).Encode(map[string]any{
				"fact": map[string]any{
					"id": factID, "value": 500000000, "unit": "USD",
					"source_id": sourceID, "document_id": documentID,
				},
				"source": map[string]any{"id": sourceID, "title": "FY2025 Report"},
				"chunk":  map[string]any{},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := tools.NewClient(srv.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	gen := memo.NewGenerator(client, slog.Default())
	resp := gen.Generate(context.Background(), companyID)

	if resp.InsufficientEvidence {
		t.Fatalf("expected memo with metrics, got insufficient: %+v", resp)
	}

	hasNumericSection := false
	for _, sec := range resp.Sections {
		if sec.Title != "Key Metrics" {
			continue
		}
		hasNumericSection = true
		if !strings.Contains(sec.Content, "[1]") {
			t.Fatalf("metric section missing citation marker: %q", sec.Content)
		}
	}
	if !hasNumericSection {
		t.Fatal("expected Key Metrics section")
	}
	if len(resp.Citations) == 0 || resp.Citations[0].FactID == "" {
		t.Fatalf("expected fact_id on citations, got %+v", resp.Citations)
	}
}

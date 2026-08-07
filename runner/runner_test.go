package runner_test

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
	"github.com/minisoria/agent/runner"
	"github.com/minisoria/agent/tools"
	"github.com/minisoria/shared/domain"
)

func TestQueryUsesToolsNotInventing(t *testing.T) {
	companyID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	factID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	sourceID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	documentID := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	calls := make([]string, 0, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case r.URL.Path == "/api/companies":
			json.NewEncoder(w).Encode(map[string]any{
				"companies": []map[string]any{{
					"id": companyID, "ticker": "ACME", "name": "Acme Therapeutics", "industry": "Biotech",
				}},
			})
		case r.URL.Path == "/api/companies/"+companyID.String()+"/metrics":
			json.NewEncoder(w).Encode(map[string]any{
				"facts": []map[string]any{{
					"id": factID, "company_id": companyID, "metric": domain.MetricRevenue,
					"value": 425000000, "unit": "USD", "as_of_date": "2026-01-01T00:00:00Z",
					"source_id": sourceID, "document_id": documentID, "confidence": 0.95,
				}},
			})
		case r.URL.Path == "/api/facts/"+factID.String():
			json.NewEncoder(w).Encode(map[string]any{
				"fact": map[string]any{
					"id": factID, "company_id": companyID, "metric": domain.MetricRevenue,
					"value": 425000000, "unit": "USD", "source_id": sourceID, "document_id": documentID,
				},
				"source": map[string]any{
					"id": sourceID, "title": "FY2025 Annual Report", "publisher": "Acme",
					"source_type": "SEC_FILING", "published_at": "2026-01-15T00:00:00Z",
				},
				"chunk": map[string]any{"page_number": 42},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := tools.NewClient(srv.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc := runner.NewService(client, slog.Default())
	resp := svc.Query(context.Background(), "What is Acme Therapeutics revenue?")

	if resp.InsufficientEvidence {
		t.Fatalf("expected evidence-backed answer, got insufficient: %q", resp.Answer)
	}
	if !strings.Contains(resp.Answer, "$425.0M") {
		t.Fatalf("answer should use tool value, got: %q", resp.Answer)
	}
	if len(resp.Citations) == 0 || resp.Citations[0].FactID == "" {
		t.Fatalf("expected fact citation, got %+v", resp.Citations)
	}
	if len(resp.Trace) == 0 {
		t.Fatal("expected tool trace")
	}
	foundSearch := false
	for _, c := range calls {
		if strings.Contains(c, "/api/companies") && !strings.Contains(c, "/metrics") {
			foundSearch = true
		}
	}
	if !foundSearch {
		t.Fatalf("expected search_companies API call, got %v", calls)
	}
}

func TestInsufficientEvidencePath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/companies" {
			json.NewEncoder(w).Encode(map[string]any{"companies": []any{}})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := tools.NewClient(srv.URL, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc := runner.NewService(client, slog.Default())
	resp := svc.Query(context.Background(), "What is Acme revenue?")

	if !resp.InsufficientEvidence {
		t.Fatalf("expected insufficient evidence, got answer %q", resp.Answer)
	}
	if !strings.Contains(resp.Answer, "couldn't find sufficient source-backed evidence") {
		t.Fatalf("unexpected answer: %q", resp.Answer)
	}
}

func TestCitationValidationRejectsUncitedNumbers(t *testing.T) {
	answer, insufficient := runner.ValidateCitations("Revenue is $100M with no markers.", nil)
	if !insufficient {
		t.Fatal("expected insufficient evidence for uncited numeric claim")
	}
	if !strings.Contains(answer, "couldn't find sufficient") {
		t.Fatalf("unexpected message: %q", answer)
	}

	citations := []runner.Citation{{Index: 1, FactID: uuid.New().String()}}
	valid, insufficient := runner.ValidateCitations("Revenue is $425.0M [1].", citations)
	if insufficient {
		t.Fatalf("expected valid cited answer, got insufficient: %q", valid)
	}
}

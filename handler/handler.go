package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/minisoria/agent/memo"
	"github.com/minisoria/agent/runner"
)

type API struct {
	Research *runner.Service
	Memo     *memo.Generator
	Logger   *slog.Logger
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.Health)
	mux.HandleFunc("POST /api/research/query", a.Query)
	mux.HandleFunc("POST /api/research/memo", a.MemoHandler)
	return cors(mux)
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "http://localhost:3003" || origin == "http://127.0.0.1:3003" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": "minisoria-agent",
		"note":    "Educational project — fictional healthcare data only. Not affiliated with Soria.",
	})
}

type queryRequest struct {
	Question string `json:"question"`
}

func (a *API) Query(w http.ResponseWriter, r *http.Request) {
	var body queryRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "request body must be valid JSON")
		return
	}
	body.Question = strings.TrimSpace(body.Question)
	if body.Question == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "question is required")
		return
	}
	resp := a.Research.Query(r.Context(), body.Question)
	writeJSON(w, http.StatusOK, resp)
}

type memoRequest struct {
	CompanyID string `json:"company_id"`
}

func (a *API) MemoHandler(w http.ResponseWriter, r *http.Request) {
	var body memoRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "request body must be valid JSON")
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(body.CompanyID))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid company_id")
		return
	}
	resp := a.Memo.Generate(r.Context(), id)
	writeJSON(w, http.StatusOK, resp)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
			"details": map[string]any{},
		},
	})
}

package runner

import (
	"github.com/google/uuid"
)

type Citation struct {
	Index       int    `json:"index"`
	FactID      string `json:"fact_id,omitempty"`
	SourceID    string `json:"source_id,omitempty"`
	DocumentID  string `json:"document_id,omitempty"`
	Title       string `json:"title,omitempty"`
	Page        *int   `json:"page,omitempty"`
	PublishedAt string `json:"published_at,omitempty"`
}

type TraceEntry struct {
	Tool          string `json:"tool"`
	DurationMS    int64  `json:"duration_ms"`
	ResultSummary string `json:"result_summary"`
}

type QueryResponse struct {
	RunID                string       `json:"run_id"`
	Answer               string       `json:"answer"`
	Citations            []Citation   `json:"citations"`
	Trace                []TraceEntry `json:"trace"`
	InsufficientEvidence bool         `json:"insufficient_evidence"`
}

type MemoSection struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type MemoResponse struct {
	RunID                string        `json:"run_id"`
	CompanyID            string        `json:"company_id"`
	Sections             []MemoSection `json:"sections"`
	Citations            []Citation    `json:"citations"`
	Trace                []TraceEntry  `json:"trace"`
	InsufficientEvidence bool          `json:"insufficient_evidence"`
}

type AgentRunPayload struct {
	RunID                uuid.UUID    `json:"run_id"`
	Question             string       `json:"question,omitempty"`
	CompanyID            string       `json:"company_id,omitempty"`
	Answer               string       `json:"answer"`
	Citations            []Citation   `json:"citations"`
	Trace                []TraceEntry `json:"trace"`
	InsufficientEvidence bool         `json:"insufficient_evidence"`
	Kind                 string       `json:"kind"`
}

const insufficientEvidenceMsg = "I couldn't find sufficient source-backed evidence to answer this question."

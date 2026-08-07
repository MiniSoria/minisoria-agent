# minisoria-agent

Tool-calling research agent + memo generation (Go).

**Educational project — fictional healthcare data only. Not affiliated with Soria.**

The agent has **no direct database access**. All tools call the Research API (`API_BASE_URL`, default `http://localhost:8083`). Every tool invocation is logged with duration.

## Run

```bash
cd agent
go run ./cmd/agent
```

Environment:

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTP_ADDR` | `:8084` | Agent HTTP server |
| `API_BASE_URL` | `http://localhost:8083` | Research API base URL |

## Endpoints

| Method | Path | Body |
|--------|------|------|
| GET | `/health` | — |
| POST | `/api/research/query` | `{ "question": "..." }` |
| POST | `/api/research/memo` | `{ "company_id": "uuid" }` |

CORS allows `http://localhost:3003`.

### Query response

```json
{
  "run_id": "uuid",
  "answer": "…with [1] citation markers",
  "citations": [{ "index": 1, "fact_id": "uuid", "source_id": "uuid" }],
  "trace": [{ "tool": "search_companies", "duration_ms": 12, "result_summary": "1 match(es)" }],
  "insufficient_evidence": false
}
```

When evidence is missing the agent returns `"I couldn't find sufficient source-backed evidence…"` and sets `insufficient_evidence: true`. It never invents numbers.

## Architecture

- `tools/` — HTTP wrappers for Research API endpoints (`search_companies`, `get_metric`, …)
- `runner/` — `DeterministicResearchRouter` maps question keywords to tool sequences; citation validation gate
- `memo/` — structured company memo sections with citations
- `handler/` — HTTP server + CORS

Run traces are returned in the response. The agent optionally `POST`s to `/api/agent/runs` when that API endpoint exists; otherwise persistence is handled by a proxy layer.

## Tests

```bash
go test ./...
```

Tests use an `httptest` mock Research API — no live DB or API required.

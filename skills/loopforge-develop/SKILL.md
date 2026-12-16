---
name: loopforge-develop
description: Contribute to the LoopForge platform codebase with correct repo/handler boundaries, documented checks, and the public HTTP/MCP API. Use when changing Go/web code, reviewing PRs, or calling /api and /mcp on a running instance. Not for Docker install/ops (use loopforge-ops).
---

# LoopForge development and API

Grounded in `AGENTS.md`, `CONTRIBUTING.md`, `docs/architecture.md`, and `docs/api/README.md`.

## Platform layout (do not blur)

Keep the Go module name `agentflow` and `AGENTFLOW_` environment variables. Domain ownership:

| Layer | Rule |
| --- | --- |
| `internal/repo` | One domain Repo per area (`CatalogRepo`, `RunsRepo`, …). Do **not** add domain methods on `Store`; `Store` only composes repos and connection lifecycle. |
| `internal/httpapi` | One handler struct per domain, wired on `Server`. Do not hang new domain methods on unrelated handlers or on `Server` itself (except service-level endpoints). |
| `migrations/` | Baseline schema, data migrations, and seeds are SQL scripts only. `repo.Open()` may AutoMigrate missing tables/columns/indexes — not seed or rewrite data. |
| `local/` | Deprecated local workflow edition; follow `local/AGENTS.md` there. Do not copy private deployment files or credentials into the public tree. |

Cross-domain collaboration uses explicit pointer injection in `newStore` / handler wiring — no circular deps, no shared kitchen-sink `deps`.

## Contribution checks (platform)

Build the embedded chatbot frontend before Go checks (Node 22+):

```bash
bash scripts/build-chatbot.sh
go test -p=2 ./... -count=1 -timeout=180s
go vet ./...
python3 scripts/check-public.py
bash scripts/scan-secrets.sh
```

Useful Make targets that exist: `make test`, `make build`, `make build-chatbot`, `make build-gate-mcp`, `make coverage`. Prefer the CONTRIBUTING sequence above for PR readiness.

Browser acceptance for auth/preferences/execution changes: see `e2e/public/README.md`. Paid model and external knowledge tests need explicit operator configuration — report skipped/not-run honestly.

## Public HTTP API

Base URL is the running platform (default `http://127.0.0.1:8090`). Authenticate with basic auth or a personal API token as documented in `docs/api/README.md`.

Discover operations:

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" \
  "$AGENTFLOW_URL/api/capabilities"
```

The JSON includes `operations` (shared by HTTP and MCP) and:

```json
"mcp":{"streamableHttp":"/mcp","stdioCommand":"agentflow-mcp"}
```

Capabilities exclude signals, OTLP, lease, and sandbox maintenance endpoints — do not invent those as public tools.

## Public MCP

### Streamable HTTP

`POST /mcp` on the running server is a JSON-RPC 2.0 MCP entry (body ≤ 4 MiB). Supported methods include `initialize`, `ping`, `tools/list`, `tools/call`, `resources/list`, `resources/templates/list`, `resources/read`, and `notifications/*` (HTTP `202`).

Tool call arguments use:

```json
{"name":"issues_dispatch","arguments":{"path":{"id":"issue-1"},"query":{},"body":{"rerun":true}}}
```

### Stdio bridge

`cmd/agentflow-mcp` proxies the same operations over stdio to a remote platform:

```bash
make build   # produces bin/agentflow-mcp among other binaries
export AGENTFLOW_API_URL="http://127.0.0.1:8090"
# optional: AGENTFLOW_API_USER / AGENTFLOW_API_PASS or AGENTFLOW_API_TOKEN
./bin/agentflow-mcp
```

`AGENTFLOW_API_URL` is required. Do not bundle a root `.mcp.json` that points at a hard-coded deployment URL; configure the client per environment.

`cmd/agentflow-gate-mcp` is the structured human-gate helper for runners/sandboxes, not a general-purpose marketplace MCP.

## What not to do

- Do not add `ensureXxx` / `migrateXxx` / `seedXxx` startup self-heal in production paths.
- Do not put new domain methods on `Store` or the wrong handler struct — fix placement first.
- Do not claim enterprise tracker defaults or private MCP servers ship in the public edition.
- LoopForge Local under `local/` is planned for sunset; keep its assets out of platform PRs unless the change is explicitly local.

## Related docs

- [Architecture](../../docs/architecture.md)
- [API reference](../../docs/api/README.md)
- [Contributing](../../CONTRIBUTING.md)
- [AGENTS.md](../../AGENTS.md)

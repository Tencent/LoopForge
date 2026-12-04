# MCP discovery and managed HTTP compatibility

The platform HTTP MCP client probes `server/discover` before initializing a
connection. Peers advertising `2026-07-28` use stateless HTTP; advertised legacy
versions use the existing `initialize` handshake. A method-not-found response or
HTTP 400/404/405 permits legacy fallback. Authentication, rate limits, network
failures and server failures do not trigger a second protocol attempt.

Discovery selects a common version, preferring `2026-07-28`, then
`2025-11-25`, `2025-06-18`, `2025-03-26`, and `2024-11-05`. Without an advertised
version list, legacy initialization retains its `2025-06-18` / `2024-11-05`
fallback. The platform's own MCP server protocol is unchanged.

## Stateless requests and results

Each stateless request carries protocol version, client identity and client
capabilities in `params._meta`, plus `Mcp-Protocol-Version` and `Mcp-Method`.
Named requests also carry `Mcp-Name`. Tool parameters annotated with
`x-mcp-header` generate `Mcp-Param-*` headers from the selected input schema.
Only reachable string, safe integer and boolean properties are supported;
invalid or ambiguous annotations exclude the tool from the exposed catalog.

Tool lists aggregate pages and retain the earliest page expiry. Missing or zero
`ttlMs` disables reuse; incompatible page cache scopes fail the list. Even public
catalogs remain isolated by bound credentials and platform caller identity.
JSON integer values and structured results are preserved without conversion to
floating point. `input_required` is reported as an unsupported interaction and
does not silently complete a call. Tool `isError` results remain business
failures, without automatic replay.

Legacy session recovery retries read-only protocol requests once after a session
404. Unknown or write tool calls are not replayed. A schema/header mismatch can
refresh and retry only an explicitly read-only request. Credential replacement
invalidates the connection and catalog and cancels its outstanding operations.
Knowledge connector read-only calls can resume after a concurrent OAuth token
refresh, while preserving the caller's cancellation.

## Managed CLI delivery

Materialized HTTP assets use the existing workspace helper as a stdio adapter:
`agentflow mcp serve <server-id>`. It accepts an exact ID from the bound runtime
configuration. Upstream URLs and headers stay in a private `mcp-upstreams.json`
file (mode `0600`), rather than CLI arguments. Native and Docker paths use the
same helper installation lifecycle; no extra proxy runtime is required.

The adapter terminates the CLI's legacy handshake and ping locally, and delegates
discovery and HTTP transport to the shared client. It exposes negotiated tools,
basic resources and prompts, preserving raw results and pagination cursors.
Subscriptions, list-change notifications and server-initiated interactions are
not advertised by the request/response adapter. Cancellation notifications stop
the matching active request. Existing stdio assets keep their delivery path.

This changes runtime configuration output, so runners need the matching updated
helper binary. No database migration or stored MCP asset rewrite is required.

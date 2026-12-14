# Dynamic rework targets

Date: 2026-12-15
Status: implemented
Related: `internal/domain/workflow.go`, `internal/engine/gate_submit.go`,
`internal/engine/node_outcome.go`, `internal/gatemcp/server.go`

## 1. Why

Today a node has exactly one failure route (`rejectTo`). An Agent that detects a
failure can only send work back to that static node. A single analysis step
cannot say "this is a frontend problem" versus "this is a design problem"
without adding one router node per possible target, and conditional edges cannot
point backwards because the execution graph must stay acyclic.

The result is either:

- all failures go back to the same implementation step, even when the root cause
  is the PRD or the design; or
- the workflow grows a mesh of script "router" nodes whose only job is to fail
  with a different static `rejectTo`.

This proposal keeps the DAG unchanged and extends the existing failure route
with a small, explicit choice made by the Agent.

## 2. Node contract

```json
{
  "id": "triage",
  "rejectTo": "backend-impl",
  "reworkTargets": ["frontend-impl", "design", "spec"]
}
```

- `rejectTo` is still the default target.
- `reworkTargets` lists additional upstream nodes the Agent may choose.
- Every target must exist, must not be the node itself, and must be a strict
  ancestor. Duplicates and a duplicate of `rejectTo` are rejected.
- A node with `reworkTargets` must also keep `rejectTo` as its fallback.

Validation runs in `domain.ValidateWorkflowRejectTargets`, already called when a
workflow is saved or published.

## 3. Agent contract

`submit_gate_result` accepts an optional `target` with `decision=rework`:

```json
{
  "decision": "rework",
  "target": "design",
  "reason": "The API contract has no idempotency rule",
  "actionRequired": "Add the idempotency key and the retry semantics"
}
```

Rules:

1. `target` is only valid with `decision=rework`.
2. If the node allows one target, it may be omitted and the engine uses it.
3. If the node allows several targets, the Agent must choose one.
4. A missing or unknown choice is a terminal `fail`, never a silent fallback.
5. The engine validates the target against the node contract before routing.

## 4. Engine behavior

- `applyGateResult(result, node)` resolves and validates the target.
- `effectiveRejectTarget(node, nodeRun)` prefers `GateResult.Target` and falls
  back to `rejectTo` for legacy workflows.
- `nodeFailedAt` uses the effective target for the rework budget, the automatic
  `Reject` call, and the error message.
- `Reject` already accepts `TargetID`, checks that the target is upstream, that
  its upstream has succeeded, and resets the target plus every descendant.
- `MaxReworks` is the rejecting node's budget against the target's
  `ReworkCount`. Exhaustion parks the node for a human decision.
- The target's feedback includes the chosen target and `actionRequired`.

## 5. Prompt and MCP

- `{{reworkTargets}}` renders the allowed targets as `id（name）` pairs.
- The gate instruction lists the targets and requires `target` when more than
  one is allowed.
- `agentflow-gate` exposes `target` in the `submit_gate_result` schema and
  rejects it on non-rework decisions.
- The gate MCP helper must be rebuilt with the platform; an old helper treats
  `target` as an unknown field.

## 6. Compatibility

- Nodes without `reworkTargets` behave exactly as before.
- Old gate results without `target` fall back to `rejectTo`.
- Old workflow snapshots remain executable.
- No database schema change; both fields live in JSON payloads.
- Human rejection continues to use the existing run reject API and is not
  restricted by the Agent's target whitelist.

## 7. Usage

1. Add an analysis or review node with `rejectTo` and `reworkTargets`.
2. Tell the role to read fixed evidence and choose the earliest stage that must
   change.
3. Submit `decision=rework` with `target` and `actionRequired`.
4. Let the engine reset the chosen stage and rerun its descendants.

The capability is intentionally narrow: it does not add edges, does not create
cycles, and cannot route to downstream or sibling work.

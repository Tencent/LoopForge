# Channel actors using their own Codex Runner login

This change adds a Codex account-login path to channel replies, answer classification, channel-originated clarification, and AI completion reports. A personal API Key keeps its existing priority. Otherwise, execution uses the responsible actor's own default Runner and revalidates the actor, project, channel and Runner before effects and before accepting results.

## Regression coverage

| Contract | Representative tests |
| --- | --- |
| Project-scoped catalog, Key priority, owner-only login | `TestBotModelCatalogRunnerLogin`, `TestBotModelCatalogRunnerUnavailableReason`, `TestBotExecutionPlanCredentials` |
| Saved model preservation and opt-in picker | `TestAssistantModelPickerSelection`, `webtest/tests/bot-runner-models.test.mjs`, `e2e/public/bot-runner-models.spec.mjs` |
| Remote execution and actor/session isolation | `TestBotCLIExecutionRemote`, `TestBotRunnerReplyRemoteActor`, `TestBotRunnerReplyActorIsolation`, `TestBotCLIExecutionActorIsolation` |
| Live revocation and write-policy changes | `TestBotRunnerReplyRebindingStopsOldTurn`, `TestBotRunnerReplyStopsAfterPolicyChange`, `TestBotRunnerRevocationDuringGeneration`, `TestBotRunnerDraftBatchStopsAfterRevocation`, `TestBotRunnerReplyRejectsDisabledCodexResult`, `TestBotRunnerClassifierRejectsRevokedTerminalResult` |
| Read-only, confirm and automatic write modes | `TestBotRunnerReplyApprovalModes` and existing draft regressions |
| Clarification starter versus answer speaker | `TestBotRunnerClarifyActors`, `TestBotRunnerClarifyClassifierActor`, `TestBotRunnerClarifyAnalysisUsesStarterRunner` |
| Trusted background origins and stale results | `TestBotRunnerClarifyJobRevalidation`, `TestBotRunnerClarifyCannotAdoptOtherJob`, `TestBotRunnerClarifyRejectsRevokedResult` |
| Run-responsible report identity and fallback | `TestBotRunnerReportResponsibleActor`, `TestBotRunnerReportContextAndFallback`, `TestBotRunnerReportDeliveryContextAndFallback`, `TestBotLookupFailureRetriesBeforeSend`, `TestBotLookupFailurePreservesInterruptedDingTalkPush` |
| Operational errors, cancellation and uncertain starts | `TestBotRunnerReplyPrerequisiteErrors`, `TestBotRunnerReplyExpiredLogin`, `TestBotRunnerReplyUncertainStart`, `TestBotRunnerCancellationDropsLateDraft`, `TestBotCLIExecutionCommittedTerminalStatus` |
| Retained retries, leases and interrupted sessions | `TestBotCLIExecutionRetainsNativeRetry`, `TestBotRunnerReportRetainsRetrySession`, `TestBotRunnerCleanupRetryAndRestart`, `TestBotRunnerCleanupMySQLLease` |
| Cleanup scope, activity protection and symlink rejection | `TestBotRunnerCleanupScope`, `TestBotRunnerCleanupSharedRoot`, `TestBotRunnerCleanupAPIAssetLinks`, `TestBotRunnerCleanupTransientDiscard`, `TestBotRunnerCleanupRejectsRedirectedNamespace`, `TestConversationPlatformPathsRejectLinks`, `TestConversationProcessRejectsExistingLinkedTransientNamespace`, `TestConversationProcessRejectsMismatchedTransientAnchor`, `TestConversationRunnerRejectsLinkedTransientPrepare` |
| Offline/old-Runner retry, fairness and bounded worker | `TestBotRunnerCleanupOldRunnerRetainsLogs`, `TestBotRunnerCleanupFailedBatchDoesNotStarve`, `TestBotRunnerCleanupDoesNotDelayConnections`, `TestBotRunnerCleanupRelativeWorkspaceRoot`, `TestBotNativeCleanupCancellationPreservesRetry` |

Protocol tests use controlled Runner/Codex fixtures. They do not by themselves prove a live subscription or IM delivery. Browser catalog tests use catalog fixtures with real platform authentication and persistence, including 1280px/390px layouts, keyboard navigation, saved selection and denied access.

## Reproducible checks

Build the embedded chatbot before Go checks:

```sh
bash scripts/build-chatbot.sh
npm --prefix webtest ci --no-audit --no-fund
npm --prefix webtest test
go test ./internal/httpapi ./internal/notification ./internal/botinteraction ./internal/runner ./internal/runtime ./internal/repo ./internal/mcpserver ./web -run 'Test.*Bot|TestReadOnlyBot|Test.*Clarif|Test.*Report|TestConversationProcess|TestRunnerCLITest|TestConversationPlatformPathsRejectLinks|TestToolContracts|TestContractOperation|TestDraftContract|TestIssueSaveContract|TestQueryParameter|TestToolInputSchema|TestAssistantModel' -count=1 -timeout=180s
go vet ./...
python3 scripts/check-public.py
bash scripts/scan-secrets.sh
git diff --check
```

Follow [the public browser suite](../../e2e/public/README.md) for the channel picker and first-run journeys. Full Linux CI remains the authority for native sandbox and real-Chromium coverage. This PR does not change the shared CI workflow or weaken its tests.

## Publication validation (2026-12-01)

On current main `52cf56e`, the official chatbot build and all 603 tests passed; all 518 console tests passed. A fresh dedicated installation built from this tree passed all five browser cases: three first-run cases and the channel picker at 1280 px and 390 px. Its process and temporary database were removed afterwards. The first browser attempt had Bot workers disabled, which intentionally puts channel configuration into maintenance mode; both picker cases failed with HTTP 503. Enabling workers in the isolated installation resolved this environment error without changing the application or tests.

An isolated MySQL 8.4 schema passed migration 050 twice with the old row preserved, empty location fields, zero lease default and the two-column index. `TestBotRunnerCleanupMySQLLease` and `TestBotRunnerCleanupMySQLQueryFiltering` passed against a separate temporary schema, which was removed afterwards. `go vet ./...`, `python3 scripts/check-public.py`, whitespace checks and the official pinned Gitleaks scan passed. The scanner ran in a disposable Linux container against an export of public candidate files.

The final integrated macOS Go run (`-p=2`, `-count=1`, `-timeout=600s`) passed with nine explicitly excluded cases. Seven subsequently passed in isolated Linux: `TestBindCLIUninstallStopsTheRunnerNamedInServicePID`, `TestBindCLIReinstallStopsTheRunnerNamedInServicePID`, `TestBindCLIUninstallStopsARunnerWhoseArgv0IsTheScript`, `TestBindCLIUninstallSignalsOnlyTheBackgroundRunner`, `TestManagedEarlyControlFailureReapsProcessBeforeCompletion`, `TestRunnerRepositoryCacheDoesNotRetryAStoppedTransfer`, and `TestProcessSandboxPathsProfilesAndCommands`. The excluded `TestEnsureRunBrowserRestoresReclaimedWorkspaceWithStaleRun` and `TestBrowserStreamPushesFramesAndRunsCommands` were not rerun and are not counted as passes. This is not an unexcluded all-green Go suite.

The final review added regressions for disabled/removed Codex providers, revoked classifier terminal results, cancellation-safe local cleanup, redirected transient namespaces, and retryable notification lookups. Each failed against its prior implementation and passed after the corresponding fix. The existing-target namespace tests cover all three namespace levels, all five lifecycle operations, unchanged external files and Runner wiring.

## Earlier implementation validation

Before refreshing the contribution onto main `52cf56e`, the implementation passed 588 chatbot tests, 511 console tests, targeted Go regressions across seven packages, and public browser acceptance (27 passed; first-run separately 3 passed). Three paid-model cases were not configured. MySQL 8.4 checks covered migration 050 twice on an old schema, unchanged defaults, the home index, lease fencing, filtering before LIMIT and failed-cleanup fairness. Platform, Runner and MCP helpers built for the supported OS/architecture combinations.

The complete macOS Go run used a short canonical temporary directory and a 600-second package timeout. Nine cases were explicitly excluded; this was not an unexcluded all-green suite. Seven process/path cases subsequently passed in isolated Linux testing. The two remaining browser cases were not counted as passed:

- `TestEnsureRunBrowserRestoresReclaimedWorkspaceWithStaleRun`
- `TestBrowserStreamPushesFramesAndRunsCommands`

An earlier clone timing failure under concurrent load passed three isolated retries and a full package rerun. A short-screen browser check failed during heavy parallel frontend work and passed in the full suite without that load. These retries are not described as first-attempt passes.

## Live Feishu smoke (2026-12-01)

A downstream build of this implementation was tested with an explicitly authorized real Feishu direct message. The bound actor had no Codex API Key before or after the test. The incoming event was received over the real channel, a Codex native session ran on that actor's recorded default Runner, and the expected tagged reply was visibly received in the native Feishu client in approximately 16 seconds. The native mapping completed, the interaction reached `replied`, and there was one send attempt. Existing core business-record fingerprints were unchanged.

This smoke used Runner 0.13.3 and Codex CLI 0.162.1. It preceded the refresh onto `52cf56e` and the final publication hardening, and was not repeated for the refreshed PR tree. It validates one direct-message reply; real group chat, write approvals, clarification rounds and completion reports remain outside that live smoke. Private endpoints, account/application IDs, credentials, deployment configuration and message logs are intentionally excluded from the contribution.

## Compatibility

- Additive migration: `migrations/050_bot_runner_sessions.sql` adds Runner location, lease and index metadata. It can be rerun; no startup data migration or seed is introduced.
- Account-login execution uses existing Runner CLI-settings support (0.10.2+). Runner 0.13.3 adds trusted transient-namespace checks before setup, asset writes and starts, plus safe remote retention cleanup. Older machines keep their legacy execution behavior, retain their logs and receive an upgrade hint; upgrading is required for these new filesystem safeguards.
- Personal API Key priority, other providers, ordinary feature pickers, existing write approvals and report fallback stay unchanged.
- Remote cleanup is anchored to the recorded actor-owned transient home. It does not delete the user's CLI login or Studio sessions. Expired leases mark interrupted mappings; they do not replay model or tool operations.

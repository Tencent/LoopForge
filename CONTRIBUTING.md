# Contributing

LoopForge has a platform at the repository root and a complementary local workflow edition in `local/`. Read the applicable `AGENTS.md` before changing either.

For platform changes, preserve upstream engine, repository and handler boundaries. Keep identity, provider and deployment adaptations explicit. Add a regression test for a behavioral fix and document schema or runner-protocol compatibility changes.

The platform binary embeds the chatbot frontend from `web/native-chat`, so build it (Node 22+) before the Go checks; this also runs the chatbot tests.

```bash
bash scripts/build-chatbot.sh
go test -p=2 ./... -count=1 -timeout=180s
go vet ./...
python3 scripts/check-public.py
bash scripts/scan-secrets.sh
```

Community contributions do not require private source manifests or hash updates. Maintainers keep source synchronization records locally, separate from the public CI checks. See [the maintenance policy](docs/upstream-sync.md).

Run the [public browser acceptance suite](e2e/public/README.md) for authentication, preferences or execution changes. Paid model and external knowledge tests require explicit operator configuration; state passed, failed, skipped and not-run checks accurately.

Platform pull requests run `core`, `webtest`, `browser`, `first-run`, `repository-checks`, and `MySQL 8.4` in parallel. The stable check `platform-required` passes when all six succeed. A repository administrator can mark it as required in GitHub branch protection.

`repository-checks` verifies Go repository and handler ownership, GitHub Actions syntax, and the numbering of new top-level SQL migrations. A new migration uses `NNN_description.sql` and a unique number greater than the target branch's highest number. `MySQL 8.4` checks selected migration, admission, lease, runner task, and assistant session cases against the MySQL version used by Compose. The full database suite is available locally with `make test-mysql MYSQL_IMAGE=mysql:8.4`.

For LoopForge Local, work inside `local/` and follow [local agent instructions](local/AGENTS.md). Identify whether a change affects Classic, Portable or shared behavior contracts. Keep these workflow assets independent from the platform and each other. Change Portable assets in `local/skills/`; rebuild generated Classic Cursor/Claude bundles with `python3 scripts/build-classic-hosts.py --write` from `local/`. Keep workflow templates generic; optional tools under `local/tools/` are distributed separately.

Run local checks from `local/`:

```bash
python3 scripts/build-classic-hosts.py --check
bash scripts/validate.sh
bash scripts/smoke-install.sh
bash scripts/smoke-npm.sh
bash scripts/smoke-curl-install.sh
bash scripts/e2e.sh
bash scripts/test-observability.sh
bash scripts/scan-secrets.sh
```

The [local E2E suite](local/tests/e2e/README.md) uses a fake host and recorded outputs, without model credentials. Describe the impact on each affected edition. Preserve existing permission behavior and user-file protection. Commit messages should follow Conventional Commits.

Public pull requests must not contain credentials, private infrastructure, employee access defaults or production datasets. Preserve existing user files. Keep source attribution and third-party licenses. Describe the problem, resulting behavior and the validation actually performed in the PR.

## Advisory AI CI review

The `AI CI review` workflow reviews same-repository PRs targeting the default branch after `validate` succeeds. It checks behavioral regressions, SQL performance, compatibility, maintainability, and test coverage gaps. Findings are advisory and appear in the run summary and a seven-day Markdown and JSON artifact. Each finding references a changed line.

To enable it, create the `ai-ci-review` GitHub Environment and set its `DEEPSEEK_API_KEY` secret. Set the repository variable `AI_GATES_ENABLED=true` once the workflow is on the default branch. Enabling the checker sends selected source diffs to DeepSeek. It uses `deepseek-flash` by default, with `DEEPSEEK_MODEL=deepseek-v4-pro` available as a repository variable. [GitHub Environment setup](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)

The checker reviews up to 48,000 bytes of source diff and skips generated, vendored, and credential file paths. Changes that exceed the limit or contain possible credentials are marked for manual review. Run the offline checker tests with `python3 -m unittest discover -s .ci/ai-gates -v`.

## Issue status labels

To help external contributors tell which issues are still under evaluation versus ready to work on, the repository uses a mutually exclusive set of status labels:

- `needs-triage`: Newly opened and awaiting maintainer classification.
- `need more info`: Needs additional details or reproduction steps before triage can proceed.
- `discussion`: Under design or roadmap discussion.
- `pending`: On hold or blocked by prerequisite architectural changes or scheduling.
- `accepted`: Confirmed and ready to be worked on.
- `in progress`: A maintainer or community contributor is actively working on it.

Collaboration labels can be combined with status labels:

- `help wanted`: Maintainers welcome community pull requests.
- `good first issue`: A scoped task suitable for a first contribution.

External contributors should look for issues labeled `accepted` together with `help wanted` (or `good first issue`). Please leave a comment on the issue before starting implementation so maintainers can mark it `in progress` and avoid duplicated effort.

#!/usr/bin/env bash
# Explicit local installation, schema initialization and catalog installation.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
source scripts/compose-upgrade.sh
lock_compose_upgrade
if [[ -e .local/platform.pid ]] && kill -0 "$(cat .local/platform.pid)" 2>/dev/null; then
  docker_access_fail 'Stop the local development platform before upgrading it.'
fi
bash scripts/configure.sh
set -a
source .env
set +a
mkdir -p .local/bin .local/workspaces
docker compose up -d --wait mysql
bash scripts/build-binaries.sh
if [[ ! -f .local/admin-password ]]; then
  (umask 077; python3 -c 'import secrets; print(secrets.token_urlsafe(18))' > .local/admin-password)
fi
python3 scripts/upgrade-db.py apply --compose --binary .local/bin/agentflow --writers-stopped --dev-admin
# Do not inherit the installation lock in the long-lived platform process.
exec 9>&-
port="${AGENTFLOW_HTTP_PORT:-8090}"
printf 'Open http://localhost:%s — account: admin — password: .local/admin-password\n' "$port"
export AGENTFLOW_RUNNER_BINARY="$PWD/.local/bin/agentflow-runner-{os}-{arch}"
export AGENTFLOW_GATE_MCP_BINARY="$PWD/.local/bin/agentflow-gate-mcp-{os}-{arch}"
printf '%s\n' "$$" > .local/platform.pid
exec .local/bin/agentflow -addr "${LOOPFORGE_BIND:-0.0.0.0}:$port" -workspaces "$PWD/.local/workspaces"

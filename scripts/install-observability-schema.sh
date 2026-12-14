#!/usr/bin/env bash
# Standalone operator command. Do not apply unrelated data upgrades.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
source scripts/compose-upgrade.sh
lock_compose_upgrade
check_compose_database columns

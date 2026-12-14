#!/usr/bin/env bash
# Compatibility entry point for the original Compose installer.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
source scripts/compose-upgrade.sh
lock_compose_upgrade
upgrade_compose_database

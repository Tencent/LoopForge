#!/usr/bin/env bash
# Explicit operator step for the Compose database, after the base tables exist.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
docker_access compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u loopforge loopforge' \
  < migrations/001_run_obs_generated_columns.sql

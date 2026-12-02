#!/usr/bin/env bash
# Bring the Compose database up to what this release reads but gorm
# AutoMigrate cannot create, after the platform is healthy (gorm has built the
# tables). PostgreSQL: migrations/postgres/001_baseline_extensions.sql, then
# migrations/postgres/seed/*.sql (ON CONFLICT DO NOTHING), the MR roles' Git
# credential instructions from 038_generic_sop_host_credentials and the
# built-in LOOP terminology from 057_loop_terminology. MySQL: the generated
# columns from migration 001, the INSERT IGNORE starter catalog, the
# 「发起 MR」 node of the built-in code delivery LOOPs from migration 033, the
# MR roles' Git credential instructions from migration 038 and the built-in
# LOOP terminology from migration 057. The Dockerfile updates of 031 and 036
# are no longer replayed: migration 050 moved Dockerfiles into the sandboxes
# and dropped their table (./start.sh pull applies it before startup). All
# steps are safe to repeat, so the installer and `./start.sh pull` run it
# every time. It ends by naming the manual migrations a database still lacks.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/docker-access.sh
source scripts/database.sh

if [[ "$LOOPFORGE_DATABASE" == postgres ]]; then
  baseline=migrations/postgres/001_baseline_extensions.sql
  seed=(migrations/postgres/seed/*.sql migrations/postgres/038_generic_sop_host_credentials.sql migrations/postgres/057_loop_terminology.sql)
else
  baseline=migrations/001_run_obs_generated_columns.sql
  seed=(migrations/seed/*.sql migrations/033_generic_sop_mr_node.sql migrations/038_generic_sop_host_credentials.sql migrations/057_loop_terminology.sql)
fi
if ! bash scripts/install-observability-schema.sh; then
  printf '\n✗ Could not add the generated columns run details need.\n' >&2
  printf '  Run %s against the LoopForge database, then retry.\n' "$baseline" >&2
  exit 1
fi
cat "${seed[@]}" | db_sql
bash scripts/manual-migration-hints.sh

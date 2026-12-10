#!/usr/bin/env bash
# Apply the repeatable SQL for this release after the platform base tables exist.
set -euo pipefail
cd "$(dirname "$0")/.."

case "${1:-}" in
  --mysql-client) client=(mysql -h mysql -u loopforge loopforge) ;;
  '')
    source scripts/docker-access.sh
    client=(docker_access compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql -u loopforge loopforge')
    ;;
  *) echo "usage: $0 [--mysql-client]" >&2; exit 2 ;;
esac

# A checkout with only one seed file would otherwise silently satisfy the glob.
for seed in migrations/seed/001_public_catalog.sql migrations/seed/002_welcome_project.sql; do
  if [[ ! -f "$seed" ]]; then
    printf 'Missing %s. Use the migrations directory from the matching release.\n' "$seed" >&2
    exit 1
  fi
done

for sql in migrations/001_run_obs_generated_columns.sql migrations/seed/*.sql \
           migrations/033_generic_sop_mr_node.sql migrations/038_generic_sop_host_credentials.sql \
           migrations/043_loop_terminology.sql migrations/044_product_delivery_review_rework.sql; do
  printf 'Applying %s\n' "$sql"
  if ! "${client[@]}" < "$sql"; then
    printf 'Failed to apply %s. Correct the error and rerun initialization.\n' "$sql" >&2
    exit 1
  fi
done

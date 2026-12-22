#!/usr/bin/env bash
# Bring the Compose database up to what this release reads but gorm
# AutoMigrate cannot create: the generated columns from migration 001, the
# INSERT IGNORE starter catalog, the 「发起 MR」 node of the built-in code delivery
# LOOPs from migration 033, the MR roles' Git credential instructions from
# migration 038, the built-in LOOP terminology from migration 043, and the
# product LOOP review's rework target from migration 044.
# The installer and `./start.sh pull` replay these steps
# after the platform is healthy.
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/docker-access.sh

# Check the running container, since a mutable tag can now name another image.
# Older and custom images may predate the label even if they support inline assets.
platform="$(docker_access compose --profile platform ps --quiet platform)"
catalog=""
if [[ -n "$platform" ]]; then
  catalog="$(docker_access inspect --format '{{with index .Config.Labels "io.loopforge.sandbox-catalog"}}{{.}}{{end}}' "$platform")"
fi
case "$catalog" in
  inline) ;;
  '')
    printf '%s\n' 'Warning: cannot verify sandbox compatibility. migrations/seed embeds Dockerfiles. Older images that require dockerfileId cannot use this seed. Check that the seed and migrations match the image tag or build commit.' >&2
    ;;
  *)
    docker_access_fail 'Incompatible sandbox format. migrations/seed embeds Dockerfiles and does not provide dockerfileId. Use the seed and migrations from the exact image tag or build commit.'
    ;;
esac

if ! bash scripts/install-observability-schema.sh; then
  printf '\n✗ Could not add the generated columns run details need.\n' >&2
  printf '  Run migrations/001_run_obs_generated_columns.sql against the LoopForge database, then retry.\n' >&2
  exit 1
fi
cat migrations/seed/*.sql \
  migrations/033_generic_sop_mr_node.sql \
  migrations/038_generic_sop_host_credentials.sql \
  migrations/043_loop_terminology.sql \
  migrations/044_product_delivery_review_rework.sql \
  | docker_access compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge'

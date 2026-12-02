#!/usr/bin/env bash
# Shared by the installer and the commands in start.sh.

compose() {
  docker_access compose --profile platform "$@"
}

lock_compose_upgrade() {
  (umask 077 && mkdir -p .local) ||
    docker_access_fail 'Cannot create .local. Check write permissions on the installation directory and retry.'
  # Keep the lock on the shell's file descriptor until the command exits.
  { exec 9>>.local/compose-upgrade.lock; } ||
    docker_access_fail 'Cannot open .local/compose-upgrade.lock. Check write permissions on .local and the lock file, then retry.'
  python3 -c 'import fcntl; fcntl.flock(9, fcntl.LOCK_EX | fcntl.LOCK_NB)' 2>/dev/null ||
    docker_access_fail 'Could not lock the installation. Wait for any running upgrade to finish and retry.'
}

sandbox_mysql() {
  compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysql --batch --skip-column-names -u loopforge loopforge'
}

apply_sandbox_migration() {
  local active_platform
  active_platform="$(compose ps --all --status running --status restarting --status paused --services platform)"
  if [[ -n "$active_platform" ]]; then
    docker_access_fail 'Stop the platform with ./start.sh stop platform. Keep MySQL running.'
  fi
  if ! sandbox_mysql < migrations/041_native_sandbox_inline_assets.sql; then
    docker_access_fail 'Sandbox migration 041 failed. Fix the migration error and retry with the platform stopped.'
  fi
  printf 'Applied sandbox migration 041.\n'
}

upgrade_sandbox_catalog() {
  local config image sandbox_catalog legacy_tables backup_dir backup
  config="$(compose config --format json platform)"
  image="$(python3 -c 'import json, sys; print(json.load(sys.stdin)["services"]["platform"]["image"])' <<< "$config")"
  sandbox_catalog="$(docker_access image inspect --format '{{index .Config.Labels "io.loopforge.sandbox-catalog"}}' "$image")"
  [[ "$sandbox_catalog" == inline ]] || return 0

  # Start MySQL by itself if the installation is stopped. Keep a running
  # database in place while the old platform is still using it.
  compose up -d --no-build --no-recreate --wait --wait-timeout 180 --pull never mysql
  legacy_tables="$(sandbox_mysql <<'SQL'
SELECT COUNT(*) FROM information_schema.tables
WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'
  AND table_name IN ('dockerfiles', 'environments');
SQL
)"
  case "$legacy_tables" in
    0) return 0 ;;
    1|2) ;;
    *) docker_access_fail 'Could not determine whether the database needs sandbox migration 041.' ;;
  esac

  if [[ "$1" != migrate ]]; then
    docker_access_fail 'This database needs sandbox migration 041. The platform was left as-is. Run ./start.sh pull when you are ready to stop it, back up the database, and upgrade.'
  fi

  compose stop platform
  backup_dir="$(mktemp -d .local/loopforge-before-041.XXXXXX)"
  backup="$backup_dir/loopforge.sql"
  if ! (
    umask 077
    compose exec -T mysql sh -c '
      MYSQL_PWD="$MYSQL_PASSWORD" exec mysqldump --single-transaction --quick \
        --no-tablespaces --set-gtid-purged=OFF --hex-blob -u loopforge loopforge
    ' > "$backup.partial"
  ); then
    rm -f -- "$backup.partial"
    rmdir "$backup_dir"
    docker_access_fail 'Database backup failed. Fix the backup error and retry the upgrade.'
  fi
  mv "$backup.partial" "$backup"
  printf 'Saved the database backup at %s.\n' "$PWD/$backup"
  apply_sandbox_migration
}

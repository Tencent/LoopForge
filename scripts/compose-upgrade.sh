#!/usr/bin/env bash
# Shared by start.sh and scripts/install.sh. Source docker-access.sh first.
# Callers hold the lock until the platform and catalog are ready. The MySQL session
# holds a second lock scoped to the target database across the whole upgrade.

compose() {
  [[ -f .env ]] || docker_access_fail 'Not installed yet. Run ./start.sh first.'
  if [[ "${LOOPFORGE_DOCKER_USE_SUDO:-0}" != 1 ]]; then
    select_docker_access || docker_access_fail 'Docker is not running, or this user cannot access it.'
  fi
  docker_access compose --profile platform "$@"
}

lock_compose_upgrade() {
  (umask 077 && mkdir -p .local)
  # Keep the lock on the shell's file descriptor until the command exits.
  # A web upgrade holds the same lock across checkout and the target script.
  if ! python3 -c 'import os,sys; sys.exit(not os.path.samestat(os.fstat(9), os.stat(".local/compose-upgrade.lock")))' 2>/dev/null; then
    exec 9>>.local/compose-upgrade.lock
  fi
  python3 -c 'import fcntl; fcntl.flock(9, fcntl.LOCK_EX | fcntl.LOCK_NB)' 2>/dev/null ||
    docker_access_fail 'Could not lock the installation. Wait for any running upgrade to finish and retry.'
}

upgrade_compose_database() {
  compose up -d --no-build --no-recreate --wait --wait-timeout 180 --pull never mysql
  python3 scripts/upgrade-db.py apply --compose
}

check_compose_database() {
  select_docker_access || docker_access_fail 'Docker is not running, or this user cannot access it.'
  python3 scripts/upgrade-db.py "$1" --compose
}

apply_sandbox_migration() {
  local active
  active="$(compose ps --all --status running --status restarting --status paused --services platform)" || return 1
  [[ -z "$active" ]] || docker_access_fail 'Stop the platform with ./start.sh stop platform. Keep MySQL running.'
  python3 scripts/upgrade-db.py sandbox --compose
}

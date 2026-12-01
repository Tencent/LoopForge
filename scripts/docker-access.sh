#!/usr/bin/env bash

docker_access() {
  # macOS /bin/bash 3.2 does not inherit an if/&& caller into a function.
  # A failing command there aborts set -e before the caller can see the status.
  # A subshell returns Docker's status instead, including to a cold install's
  # image inspect and to the automatic mirror pull fallback.
  if [[ "${LOOPFORGE_DOCKER_USE_SUDO:-0}" == 1 ]]; then
    require_sudo
    ( command sudo -n docker "$@" )
  else
    ( command docker "$@" )
  fi
}

docker_access_fail() {
  printf '\n✗ %s\n' "$1" >&2
  exit 1
}

# Preserve the existing owner's name when upgrading a single-host Compose installation.
preserve_workspace_hostname() {
  local container hostname
  [[ -f .env ]] || return 0
  if [[ -n "${LOOPFORGE_WORKSPACE_HOSTNAME:-}" ]] || grep -Eq "^[[:space:]]*(export[[:space:]]+)?LOOPFORGE_WORKSPACE_HOSTNAME=['\"]?[a-zA-Z0-9]" .env; then
    return 0
  fi
  container=$(docker_access compose --profile platform ps --all --quiet platform) || return 1
  [[ -n "$container" ]] || return 0
  hostname=$(docker_access inspect --format '{{.Config.Hostname}}' "$container") || return 1
  if [[ ! "$hostname" =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*$ ]]; then
    docker_access_fail 'Could not determine the existing workspace hostname from the platform container.'
  fi
  printf '\nLOOPFORGE_WORKSPACE_HOSTNAME=%s\n' "$hostname" >> .env
}

require_sudo() {
  command -v sudo >/dev/null || docker_access_fail 'Administrator access is required for Docker. Install sudo or ask an administrator to grant Docker access.'
  if ! sudo -n true 2>/dev/null; then
    [[ -t 0 ]] || docker_access_fail 'Docker requires sudo. Run sudo -v in a terminal first, then rerun the installer; or configure rootless Docker.'
    sudo -v || docker_access_fail 'Could not obtain administrator access for Docker.'
  fi
}

as_root() {
  if [[ $(id -u) -eq 0 ]]; then
    "$@"
  else
    require_sudo
    sudo -n "$@"
  fi
}

select_docker_access() {
  docker_access info >/dev/null 2>&1 && return 0
  if [[ $(uname -s) == Linux && $(id -u) -ne 0 ]]; then
    require_sudo
    if sudo -n docker info >/dev/null 2>&1; then
      export LOOPFORGE_DOCKER_USE_SUDO=1
      return 0
    fi
  fi
  return 1
}

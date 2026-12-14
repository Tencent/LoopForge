#!/usr/bin/env bash
# Start LoopForge from the published GHCR image pinned in compose.yaml
# (default), or build this checkout for development.
#
# Usage:
#   ./start.sh            install/start in the background (same as -d)
#   ./start.sh -d         install/start in the background
#   ./start.sh logs       follow platform logs
#   ./start.sh stop [service]
#                         stop containers and keep their data
#   ./start.sh down       remove containers, keep data volumes
#   ./start.sh restart    apply pending migrations and restart with the configured local image
#   ./start.sh pull       refresh images and recreate changed containers
#                         check and migrate legacy Compose data before startup
#   ./start.sh upgrade-plan   inspect pending SQL without changing data
#   ./start.sh upgrade-check  require the current release before starting workers
#   ./start.sh migrate-sandboxes
#                         apply migration 041 while the platform is stopped
#   ./start.sh dev        build this checkout (compose.dev.yaml) and start it
#   ./start.sh release    switch a source-built installation back to GHCR
#   ./start.sh export-images <archive.tar>
#                         save the release images for the current architecture
#   ./start.sh load-images <archive.tar>
#                         load the saved images on an offline host
#   ./start.sh            time ghcr.io and ghcr.nju.edu.cn, then pull the faster one
#   MIRROR=ghcr.io ./start.sh
#                         pull ghcr.io directly
#   MIRROR=ghcr.nju.edu.cn ./start.sh
#                         pull ghcr.io images from that host and tag them back
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
source scripts/docker-access.sh
source scripts/ghcr-mirror.sh
source scripts/offline-images.sh

source scripts/compose-upgrade.sh

cmd="${1:--d}"
shift || true
case "$cmd" in
  up|-d|detach) bash scripts/install.sh ;;
  dev) LOOPFORGE_BUILD_FROM_SOURCE=1 bash scripts/install.sh ;;
  release) COMPOSE_FILE=compose.yaml bash scripts/install.sh --release ;;
  pull)
    # Docker is selected before the speed test: a faster Nanjing mirror pulls
    # immediately, and the direct ghcr.io path needs it too.
    [[ -f .env ]] || docker_access_fail 'Not installed yet. Run ./start.sh first.'
    select_docker_access || docker_access_fail 'Docker is not running, or this user cannot access it.'
    lock_compose_upgrade
    bash scripts/configure.sh --project-credential-key
    preserve_workspace_hostname
    # An exported empty value would override the configured key in Compose.
    [[ -n "${AGENTFLOW_PROJECT_CREDENTIAL_KEY:-}" ]] || unset AGENTFLOW_PROJECT_CREDENTIAL_KEY
    if offline_install_enabled; then
      require_offline_images
    else
      if mirror_published_ghcr always; then
        compose pull --policy always mysql
      else
        compose pull --ignore-buildable --policy always
      fi
      pull_release_browser_image always
    fi
    upgrade_compose_database
    # Use the images just pulled and inspected, including for mutable tags.
    compose up -d --no-build --wait --wait-timeout 180 --pull never
    ;;
  export-images)
    [[ $# == 1 && -n "$1" ]] || docker_access_fail 'Usage: ./start.sh export-images <archive.tar>'
    select_docker_access || docker_access_fail 'Docker is not running, or this user cannot access it.'
    bash scripts/configure.sh
    export_offline_images "$1"
    ;;
  load-images)
    [[ $# == 1 && -f "$1" && -r "$1" ]] || docker_access_fail 'Usage: ./start.sh load-images <archive.tar>'
    select_docker_access || docker_access_fail 'Docker is not running, or this user cannot access it.'
    docker_access image load < "$1"
    ;;
  migrate-sandboxes)
    [[ -f .env ]] || docker_access_fail 'Not installed yet. Run ./start.sh first.'
    lock_compose_upgrade
    apply_sandbox_migration
    ;;
  logs) compose logs -f "${@:-platform}" ;;
  stop) compose stop "$@" ;;
  down)
    select_docker_access || docker_access_fail 'Docker is not running, or this user cannot access it.'
    preserve_workspace_hostname
    compose down --remove-orphans
    ;;
  upgrade-plan) check_compose_database plan ;;
  upgrade-check) check_compose_database check ;;
  restart)
    [[ -f .env ]] || docker_access_fail 'Not installed yet. Run ./start.sh first.'
    select_docker_access || docker_access_fail 'Docker is not running, or this user cannot access it.'
    lock_compose_upgrade
    preserve_workspace_hostname
    upgrade_compose_database
    # restart would reuse the previous container even after a local image
    # update. Only roll the platform. The upgrade already verified MySQL.
    compose stop platform
    compose up -d --no-build --wait --wait-timeout 180 --pull never --no-deps platform
    ;;
  build)
    echo 'The default start uses the published GHCR image (no local build).' >&2
    echo 'For a source build: ./start.sh dev' >&2
    exit 1
    ;;
  *)
    echo "unknown: $cmd" >&2
    echo 'usage: ./start.sh [-d|logs|stop|down|restart|pull|upgrade-plan|upgrade-check|migrate-sandboxes|dev|release|export-images|load-images]' >&2
    exit 1
    ;;
esac

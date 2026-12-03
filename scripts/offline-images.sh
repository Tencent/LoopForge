#!/usr/bin/env bash
# These helpers only transfer Docker images. The target installation creates
# its own data directories, database, and credentials.

offline_install_enabled() (
  if [[ -z "${LOOPFORGE_OFFLINE:-}" && -r .env ]]; then
    source .env
  fi
  [[ "${LOOPFORGE_OFFLINE:-}" == 1 ]]
)

# Fork: the database service sits in its own profile (postgres or mysql).
offline_compose_images() {
  docker_access compose --profile platform --profile "${LOOPFORGE_DATABASE:-postgres}" config --images | sort -u
}

release_browser_image() {
  local settings platform_image browser
  settings="$(docker_access compose --profile platform config --format json platform | python3 -c '
import json, sys
service = json.load(sys.stdin)["services"]["platform"]
env = service.get("environment", {})
print(service["image"])
print((env.get("AGENTFLOW_BROWSER") or "").strip().lower())
print((env.get("AGENTFLOW_BROWSER_IMAGE") or "").strip())
')" || return 1
  platform_image="${settings%%$'\n'*}"
  browser="${settings#*$'\n'}"
  case "${browser%%$'\n'*}" in
    off|0|false|no) return 0 ;;
  esac
  if [[ "$browser" == *$'\n'* && -n "${browser#*$'\n'}" ]]; then
    printf '%s\n' "${browser#*$'\n'}"
    return 0
  fi
  docker_access image inspect --format '{{with index .Config.Labels "io.loopforge.browser-image"}}{{.}}{{end}}' "$platform_image"
}

require_offline_images() {
  local images image browser
  images="$(offline_compose_images)" || return 1
  while IFS= read -r image; do
    [[ -n "$image" ]] || continue
    docker_access image inspect "$image" >/dev/null 2>&1 ||
      docker_access_fail "Offline image $image is missing. Load the matching release archive and try again."
  done <<< "$images"
  browser="$(release_browser_image)" || return 1
  if [[ -n "$browser" ]] && ! docker_access image inspect "$browser" >/dev/null 2>&1; then
    docker_access_fail "Offline browser image $browser is missing. Load the archive that includes it."
  fi
}

export_offline_images() (
  local archive="$1" images image browser temporary
  [[ ! -e "$archive" && ! -L "$archive" ]] || docker_access_fail "Archive already exists: $archive"
  images="$(offline_compose_images)"
  local refs=()
  while IFS= read -r image; do
    [[ -n "$image" ]] || continue
    refs+=("$image")
  done <<< "$images"
  for image in "${refs[@]}"; do
    [[ "$image" != *@* ]] || docker_access_fail "Use a version tag for $image when exporting a portable image archive."
    docker_access image inspect "$image" >/dev/null 2>&1 || docker_access image pull "$image"
  done
  browser="$(release_browser_image)"
  if [[ -n "$browser" ]]; then
    [[ "$browser" != *@* ]] || docker_access_fail "Use a version tag for $browser when exporting a portable image archive."
    docker_access image inspect "$browser" >/dev/null 2>&1 || docker_access image pull "$browser"
    refs+=("$browser")
  fi
  temporary="$(mktemp -- "${archive}.XXXXXX")"
  trap 'rm -f -- "$temporary"' EXIT
  docker_access image save "${refs[@]}" > "$temporary"
  ln -- "$temporary" "$archive"
  printf 'Saved images to %s.\n' "$archive"
)

#!/usr/bin/env bash
# For a single systemd host managing all API and worker instances in this
# deployment. Each service must point at the target binary before 'start'.
set -euo pipefail
read -r -a units <<< "${LOOPFORGE_UNITS:?Specify all API and worker service units}"
(( ${#units[@]} > 0 ))
for unit in "${units[@]}"; do
  [[ "$unit" =~ ^loopforge[-a-zA-Z0-9_@.]*\.service$ ]] || exit 2
done
case "$1" in
  preflight)
    for unit in "${units[@]}";do
      [[ "$(systemctl show "$unit" --property=LoadState --value)" == loaded ]]
      config="$(systemctl show "$unit" --property=ExecStart --value)"
      [[ "$config" == *"path=$2 ;"* ]] || { echo "Unexpected ExecStart in $unit" >&2; exit 1; }
    done
    ;;
  drain) systemctl stop "${units[@]}" ;;
  writers)
    total=0
    for unit in "${units[@]}";do
      state="$(systemctl show "$unit" --property=ActiveState --value)"
      [[ "$state" == inactive ]] || total=$((total+1))
    done
    printf '%d\n' "$total"
    ;;
  start) systemctl start "${units[@]}" ;;
  ready)
    for unit in "${units[@]}";do systemctl is-active --quiet "$unit";done
    curl --fail --silent --show-error --max-time 15 "${LOOPFORGE_HEALTH_URL:-http://127.0.0.1:8080/api/health}" >/dev/null
    ;;
  *) exit 2 ;;
esac

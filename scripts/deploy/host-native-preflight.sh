#!/usr/bin/env bash
# Read-only host-native release gate. Never starts, stops, or writes services.
set -euo pipefail

blocked() {
  printf 'BLOCKED: %s\n' "$1" >&2
  exit 2
}

usage() {
  printf '%s\n' \
    'Host-native LoopForge preflight (read-only; never deploys)' \
    'Required: --repo --candidate --rollback --backend-pid --runner-pid' \
    '          --backend-service --proxy-service --backup --restore-receipt --drain-receipt' \
    'Optional: --socket /var/run/docker.sock --proc-root /proc' \
    'A passing precheck does not constitute a migration/restore or live certification.'
}

repo=''
candidate=''
rollback=''
backend_pid=''
runner_pid=''
backend_service=''
proxy_service=''
backup=''
restore_receipt=''
drain_receipt=''
socket='/var/run/docker.sock'
proc_root='/proc'

if (( $# == 0 )); then
  blocked 'missing required preflight evidence; see --help'
fi
while (( $# > 0 )); do
  case "$1" in
    --help|-h) usage; exit 0 ;;
    --repo|--candidate|--rollback|--backend-pid|--runner-pid|--backend-service|--proxy-service|--backup|--restore-receipt|--drain-receipt|--socket|--proc-root)
      key="$1"
      shift
      (( $# > 0 )) || blocked 'option value missing'
      case "$key" in
        --repo) repo="$1" ;;
        --candidate) candidate="$1" ;;
        --rollback) rollback="$1" ;;
        --backend-pid) backend_pid="$1" ;;
        --runner-pid) runner_pid="$1" ;;
        --backend-service) backend_service="$1" ;;
        --proxy-service) proxy_service="$1" ;;
        --backup) backup="$1" ;;
        --restore-receipt) restore_receipt="$1" ;;
        --drain-receipt) drain_receipt="$1" ;;
        --socket) socket="$1" ;;
        --proc-root) proc_root="$1" ;;
      esac
      shift
      ;;
    *) blocked 'unknown option' ;;
  esac
done

[[ -d "$repo" && -x "$candidate" && -x "$rollback" ]] ||
  blocked 'repo, candidate and rollback binary must exist'
[[ -n "$backend_service" && -n "$proxy_service" ]] ||
  blocked 'managed backend service and ingress proxy service required'
[[ "$backend_pid" =~ ^[1-9][0-9]*$ && "$runner_pid" =~ ^[1-9][0-9]*$ ]] ||
  blocked 'numeric backend and Runner process IDs required'
[[ -s "$backup" && -s "$restore_receipt" && -s "$drain_receipt" ]] ||
  blocked 'nonempty database backup, tested restore receipt and drain receipt required'

test_mode=0
if [[ "$proc_root" != '/proc' || "$socket" != '/var/run/docker.sock' ]]; then
  [[ "$(printenv LOOPFORGE_PREFLIGHT_TEST_MODE 2>/dev/null || true)" == 1 ]] ||
    blocked 'custom process root or socket only allowed for explicit test fixtures'
  test_mode=1
fi
[[ -e "$socket" ]] || blocked 'Docker socket not present'
if (( test_mode == 0 )); then
  [[ -S "$socket" ]] || blocked 'Docker socket is not a socket'
  [[ "$(git -C "$repo" symbolic-ref --short HEAD 2>/dev/null || true)" == main ]] ||
    blocked 'production preflight requires checked-out main branch'
  [[ -z "$(git -C "$repo" status --porcelain 2>/dev/null || true)" ]] ||
    blocked 'production preflight requires clean Git working tree'
fi

head_rev="$(git -C "$repo" rev-parse HEAD 2>/dev/null || true)"
[[ "$head_rev" =~ ^[[:xdigit:]]{40}$ ]] || blocked 'unable to resolve exact Git HEAD revision'

binary_revision() {
  go version -m "$1" 2>/dev/null |
    sed -n 's/^[[:space:]]*build[[:space:]]*vcs.revision=//p' |
    head -n 1
}
candidate_rev="$(binary_revision "$candidate" || true)"
rollback_rev="$(binary_revision "$rollback" || true)"
[[ "$candidate_rev" == "$head_rev" ]] ||
  blocked 'candidate binary vcs.revision differs from exact Git HEAD'
[[ "$rollback_rev" =~ ^[[:xdigit:]]{40}$ && "$rollback_rev" != "$candidate_rev" ]] ||
  blocked 'rollback binary revision missing or identical to candidate'

systemctl --user is-active "$backend_service" >/dev/null 2>&1 ||
  blocked 'managed backend service is not active'
systemctl --user is-active "$proxy_service" >/dev/null 2>&1 ||
  blocked 'ingress proxy service is not active'

docker_gid="$(stat -c '%g' "$socket" 2>/dev/null || true)"
[[ "$docker_gid" =~ ^[0-9]+$ ]] || blocked 'cannot inspect Docker socket group'
for proc_id in "$backend_pid" "$runner_pid"; do
  status_path="$proc_root/$proc_id/status"
  [[ -r "$status_path" ]] || blocked 'backend or Runner process not alive'
  if ! awk '$1 == "Groups:" { for (i = 2; i <= NF; ++i) print $i }' "$status_path" |
      grep -Fxq "$docker_gid"; then
    blocked 'backend or Runner lacks Docker group membership'
  fi
done

backup_sha="$(sha256sum "$backup" 2>/dev/null | awk '{ print $1 }')"
[[ "$backup_sha" =~ ^[[:xdigit:]]{64}$ ]] || blocked 'unable to hash database backup'
grep -Fxq "backup_sha256=$backup_sha" "$restore_receipt" ||
  blocked 'restore receipt does not match exact backup SHA-256'
grep -Fxq 'restore_ok=true' "$restore_receipt" ||
  blocked 'restore receipt has no successful restore attestation'

drained_epoch="$(sed -n 's/^drained_at_epoch=//p' "$drain_receipt" | head -n 1)"
[[ "$drained_epoch" =~ ^[0-9]+$ ]] || blocked 'drain receipt missing timestamp'
grep -Fxq 'active_runs=0' "$drain_receipt" ||
  blocked 'drain receipt does not attest zero active runs'
now_epoch="$(date +%s)"
(( drained_epoch <= now_epoch && now_epoch - drained_epoch <= 600 )) ||
  blocked 'drain receipt too old or in future'

if (( test_mode == 1 )); then
  printf '%s\n' 'PRECHECK PASS (TEST FIXTURE ONLY — NOT PRODUCTION EVIDENCE)'
else
  printf '%s\n' 'PRECHECK PASS (read-only evidence check, not a deploy or certification)'
fi
printf '%s\n' 'Operator must separately verify restore, ingress drain, reversible cutover and API/Runner health.'

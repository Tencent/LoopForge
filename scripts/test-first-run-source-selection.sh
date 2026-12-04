#!/usr/bin/env bash
set -euo pipefail

# Exercise the exact shell body of platform.yml's first-run install step.
# All commands are isolated fakes; this never touches Docker, GitHub, or live services.
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
step_yaml="$repo_root/.github/workflows/platform.yml"
fixture_dir="$(mktemp -d)"
trap 'rm -rf "$fixture_dir"' EXIT

awk '
  /^      - name: Install the pinned release, or build this checkout when the release cannot run it$/ { found=1; next }
  found && /^        run: \|$/ { body=1; next }
  body && /^      - / { exit }
  body { sub(/^          /,""); print }
' "$step_yaml" > "$fixture_dir/install-step.sh"

if ! grep -q './start.sh' "$fixture_dir/install-step.sh"; then
  echo 'FAIL: first-run install step missing or not extractable' >&2
  exit 1
fi

mkdir -p "$fixture_dir/mock-bin"
printf '%s\n' 'image: ${LOOPFORGE_IMAGE:-ghcr.io/tencent/loopforge:0.4.3}' > "$fixture_dir/compose.yaml"

cat > "$fixture_dir/start.sh" <<'MOCK_START'
#!/usr/bin/env bash
printf '%s\n' "$*" > "$TEST_RECEIPT"
MOCK_START
cat > "$fixture_dir/mock-bin/docker" <<'MOCK_DOCKER'
#!/usr/bin/env bash
printf 'docker %s\n' "$*" >> "$TEST_CALLS"
if [[ "$1" == "manifest" && "$2" == "inspect" ]]; then
  exit "${MOCK_DOCKER_STATUS:-0}"
fi
echo 'FAIL: unexpected docker invocation' >&2
exit 91
MOCK_DOCKER
cat > "$fixture_dir/mock-bin/git" <<'MOCK_GIT'
#!/usr/bin/env bash
printf 'git %s\n' "$*" >> "$TEST_CALLS"
case "$1" in
  fetch) exit "${MOCK_GIT_FETCH_STATUS:-0}" ;;
  diff) exit "${MOCK_GIT_DIFF_STATUS:-0}" ;;
esac
echo 'FAIL: unexpected git invocation' >&2
exit 92
MOCK_GIT
chmod +x "$fixture_dir/start.sh" "$fixture_dir/mock-bin/docker" "$fixture_dir/mock-bin/git"

case_count=0
run_case() {
  local label="$1" event="$2" docker_status="$3" fetch_status="$4" diff_status="$5" expected="$6" expected_calls="$7"
  local calls="$fixture_dir/calls" receipt="$fixture_dir/receipt"
  : > "$calls"
  : > "$receipt"
  (
    cd "$fixture_dir"
    export PATH="$fixture_dir/mock-bin:$PATH"
    export GITHUB_EVENT_NAME="$event"
    export MOCK_DOCKER_STATUS="$docker_status"
    export MOCK_GIT_FETCH_STATUS="$fetch_status"
    export MOCK_GIT_DIFF_STATUS="$diff_status"
    export TEST_CALLS="$calls" TEST_RECEIPT="$receipt"
    bash "$fixture_dir/install-step.sh"
  ) > "$fixture_dir/output.log" 2>&1 || {
    echo "FAIL: $label exited nonzero" >&2
    sed -n '1,20p' "$fixture_dir/output.log" >&2
    exit 1
  }
  if [[ "$(tr -d '\n' < "$receipt")" != "$expected" ]]; then
    echo "FAIL: $label chose $(<"$receipt"), expected $expected" >&2
    exit 1
  fi
  if [[ "$(wc -l < "$calls" | tr -d ' ')" != "$expected_calls" ]]; then
    echo "FAIL: $label made unexpected number of docker/git calls" >&2
    sed -n '1,15p' "$calls" >&2
    exit 1
  fi
  case_count=$((case_count + 1))
  echo "PASS $label"
}

# On PRs, never use an old published release: test this exact code checkout.
run_case 'PR builds checkout without querying release' pull_request 0 0 0 dev 0
run_case 'PR still builds checkout if remote commands would fail' pull_request 2 2 2 dev 0
# Existing release smoke and schema fallback must retain their semantics.
run_case 'push tests published release when compatible' push 0 0 0 -d 3
run_case 'push builds checkout when image is missing' push 1 0 0 dev 1
run_case 'push uses published release if tag comparison unavailable' push 0 1 0 -d 2
run_case 'push builds checkout when schema diverged' push 0 0 1 dev 3

echo "PASS: $case_count first-run install decisions verified with isolated mocks"

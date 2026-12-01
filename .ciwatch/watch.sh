#!/usr/bin/env bash
# waits for checks of PRs 1677,1678 to finish; exit 0 = all green, 1 = some failed, 2 = timeout
source /tmp/gh.sh
end=$((SECONDS+2400))
while [ $SECONDS -lt $end ]; do
  pending=0; failed=""
  for n in 1678; do
    out=$(gh pr view $n --repo Tencent/LoopForge --json statusCheckRollup --jq '[.statusCheckRollup[]?|select(.status!="COMPLETED")]|length' 2>/dev/null) || { pending=1; continue; }
    f=$(gh pr view $n --repo Tencent/LoopForge --json statusCheckRollup --jq '[.statusCheckRollup[]?|select(.conclusion=="FAILURE" or .conclusion=="TIMED_OUT" or .conclusion=="CANCELLED")|.name]|join(",")')
    [ "${out:-1}" -gt 0 ] && pending=1
    [ -n "$f" ] && failed="$failed $n:$f"
  done
  if [ -n "$failed" ]; then echo "FAILED:$failed"; exit 1; fi
  [ $pending -eq 0 ] && { echo "ALL GREEN"; exit 0; }
  sleep 45
done
echo "TIMEOUT"; exit 2

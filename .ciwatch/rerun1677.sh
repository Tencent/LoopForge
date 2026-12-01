#!/usr/bin/env bash
source /tmp/gh.sh
# once run 46745366095 finishes, rerun its failed jobs (transient ghcr.io EOF)
for i in $(seq 1 80); do
  st=$(gh api repos/Tencent/LoopForge/actions/runs/46745366095 --jq .status)
  if [ "$st" = "completed" ]; then gh run rerun 46745366095 --repo Tencent/LoopForge --failed 2>&1 | tail -1; exit $?; fi
  sleep 20
done
echo TIMEOUT; exit 2

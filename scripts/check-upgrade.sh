#!/bin/sh
# Read-only Compose barrier. All writes are made by the deployment tool before
# Compose starts the platform. No Python or platform credentials are needed.
set -eu
cd /migrations
digest=$(
  {
    cat upgrade.list runtime-schema.txt
    while read -r phase file; do
      [ -n "$phase" ] && [ "$phase" != '#' ] || continue
      cat "$file" || exit 1
    done < upgrade.list
  } | sha256sum
)
digest=${digest%% *}
lock="SHA2(CONCAT('lf:upgrade:',DATABASE()),256)"
result=$(mysql --no-defaults -BN --skip-reconnect -h mysql -u loopforge loopforge <<SQL
SELECT GET_LOCK($lock,0);
SELECT COUNT(*) FROM loopforge_upgrade_release WHERE id=1 AND manifest_sha256='$digest';
SELECT COUNT(*) FROM loopforge_upgrade_history WHERE state<>'applied';
SELECT COUNT(*) FROM information_schema.columns
 WHERE table_schema=DATABASE() AND table_name='run_artifacts' AND column_name='content' AND data_type='text';
$(cat 061_verify_runtime_schema.sql)
SQL
) || result=error
# Use the same read-only inspection and contract as the upgrade process.
# Extra legacy columns and indexes are permitted. Missing or reordered keys
# and a partial result (e.g. a dropped connection) must block a direct start.
if ! printf '%s\n' "$result" | awk '
  NR == FNR {for (i = 2; i <= NF; i++) {want[$1, $i] = 1; count++}; next}
  FNR <= 4 {if ($0 != (FNR <= 2 ? "1" : "0")) bad = 1; next}
  $0 == "inventory-complete" {complete = 1; next}
  ($1, $2) in want {delete want[$1, $2]; matched++}
  END {if (bad || !complete || !count || matched != count) exit 1}
' runtime-schema.txt -; then
  echo "Database upgrade pending or already in progress. Run ./start.sh before starting the platform." >&2
  exit 1
fi

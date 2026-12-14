#!/bin/sh
# Read-only Compose barrier. All writes are made by the deployment tool before
# Compose starts the platform. No Python or platform credentials are needed.
set -eu
cd /migrations
digest=$(
  {
    cat upgrade.list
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
SQL
) || result=error
if [ "$result" != "1
1
0
0" ]; then
  echo "Database upgrade pending or already in progress. Run ./start.sh before starting the platform." >&2
  exit 1
fi

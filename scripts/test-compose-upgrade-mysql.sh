#!/usr/bin/env bash
# Exercise the deployment scripts against a disposable local MySQL server.
# No Docker daemon, network listener, existing DSN or project .env is used.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d /tmp/loopforge-upgrade.XXXXXX)"
cleanup() {
  if [[ -n "${server_pid:-}" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" || true
  fi
  rm -rf -- "$tmp"
}
trap cleanup EXIT
binary="${LOOPFORGE_UPGRADE_TEST_BINARY:-}"
if [[ -z "$binary" ]]; then
  binary="$tmp/agentflow"
  go build -p 1 -o "$binary" ./cmd/agentflow
fi
[[ "$binary" == /* && -x "$binary" ]] || { echo 'Specify an absolute test binary path.' >&2; exit 1; }
cp -R migrations "$tmp/migrations"
mkdir "$tmp/scripts"
cp scripts/{upgrade-db.py,upgrade_mysql.py} "$tmp/scripts/"
cd "$tmp"
export HOME="$tmp" MYSQL_TEST_LOGIN_FILE="$tmp/no-login"
unset MYSQL_HOST MYSQL_PWD MYSQL_TCP_PORT MYSQL_UNIX_PORT
server=(mysqld --no-defaults --datadir="$tmp/data" --skip-networking --mysqlx=OFF
  --socket="$tmp/mysql.sock" --pid-file="$tmp/mysql.pid" --log-error="$tmp/mysql.log"
  --character-set-server=utf8mb4 --collation-server=utf8mb4_unicode_ci)
client=(--no-defaults --protocol=SOCKET --socket="$tmp/mysql.sock" -u root)
"${server[@]}" --initialize-insecure || { cat mysql.log; exit 1; }
"${server[@]}" &
server_pid=$!
for _ in {1..100}; do
  if mysql "${client[@]}" -e 'SELECT 1' >/dev/null 2>&1; then break; fi
  sleep 0.2
done
mysql "${client[@]}" -e 'CREATE DATABASE loopforge; CREATE DATABASE restored;' || { cat mysql.log; exit 1; }

export AGENTFLOW_MYSQL_DSN="root@unix($tmp/mysql.sock)/loopforge"
export AGENTFLOW_BOT_WORKERS_ENABLED=true
unset AGENTFLOW_CREDENTIAL_KEYS AGENTFLOW_PROJECT_CREDENTIAL_KEY
upgrade_mysql() {
  mysql "${client[@]}" --batch --skip-column-names --default-character-set=utf8mb4 loopforge
}
up() { python3 scripts/upgrade-db.py "$@"; }
upgrade_database() { up apply --writers-stopped --binary "$binary"; }
expect() {
  local actual
  actual="$(upgrade_mysql <<< "$2")"
  [[ "$actual" == "$1" ]] || { echo "Expected $1, got $actual for $2" >&2; exit 1; }
}

# Neither read-only command can create tables. The check must block a cold start.
up plan >plan
if up check >status; then exit 1; else [[ "$?" == 2 ]]; fi
expect 0 'SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE();'
if up apply --binary "$binary" >/dev/null 2>&1; then exit 1; fi
# On a second empty schema two independent upgrade processes must converge.
mysql "${client[@]}" -e 'CREATE DATABASE fresh;'
(
  export AGENTFLOW_MYSQL_DSN="root@unix($tmp/mysql.sock)/fresh"
  upgrade_database >first &
  first=$!
  upgrade_database >second &
  second=$!
  wait "$first"
  wait "$second"
  up check
  grep -q 'No pending migrations' first second
  # A fresh install applies exactly the catalogued install phases, once per script.
  awk '$1 ~ /^(metadata|columns|catalog|backfill)$/ {print $2}' migrations/upgrade.list | LC_ALL=C sort > expected
  mysql "${client[@]}" -NB fresh -e "SELECT script FROM loopforge_upgrade_history WHERE state='applied' AND attempts=1" | LC_ALL=C sort > applied
  diff -u expected applied
  mysql "${client[@]}" -NB fresh -e "SELECT COUNT(*) FROM loopforge_upgrade_history WHERE attempts<>1 OR state<>'applied'" | grep -qx 0
  echo 'PASS: empty database, concurrent apply, exactly one catalog installation'
  mysql "${client[@]}" fresh -e "ALTER TABLE runner_tasks DROP INDEX idx_runner_tasks_run_state, DROP COLUMN run_id, DROP COLUMN action; ALTER TABLE issues DROP INDEX idx_issues_page"
  if up check >status; then exit 1; else [[ "$?" == 2 ]]; fi
  grep -q 'runner_tasks.run_id' status
  grep -q 'issues.@idx_issues_page' status
  upgrade_database
  up check
  mysql "${client[@]}" fresh -e "ALTER TABLE issues DROP INDEX idx_issues_page, ADD INDEX idx_issues_page (id,project_id)"
  if up check >status 2>&1; then exit 1; fi
  grep -q 'Incompatible key issues.@idx_issues_page' status
  echo 'PASS: detect physical drift, repair missing objects, reject conflicting key'
)
# Use the platform to create a real base schema, then reproduce old data.
"$binary" -credential-action status >/dev/null
upgrade_mysql <<'SQL'
DROP TABLE bot_interactions,user_git_http_credentials;
CREATE TABLE bot_interactions (id VARCHAR(64) PRIMARY KEY, reply TEXT) CHARSET=utf8mb3;
INSERT INTO bot_interactions (id,reply) VALUES ('old', '原文');
INSERT INTO user_configs (user_id,git_token,gongfeng_refresh_token) VALUES (1,' test-only ',NULL), (2,'private:managed',NULL), (3,'oauth2:managed',NULL), (4,'grant','refresh');
ALTER TABLE run_artifacts MODIFY content TEXT COLLATE utf8mb4_bin NOT NULL;
INSERT INTO run_artifacts (id,content) VALUES ('example','old artifact');
CREATE TABLE dockerfiles LIKE sandboxes;
INSERT INTO sandboxes VALUES ('native-old','Legacy native',JSON_OBJECT('driver','seatbelt'));
INSERT INTO dockerfiles VALUES ('old', 'Legacy', JSON_OBJECT('content', 'FROM scratch'));
INSERT INTO skills (id,payload,updated_at) VALUES ('a', JSON_OBJECT('content', '旧技能'), NOW()), ('b', JSON_OBJECT('content','old'), NOW());
INSERT INTO skill_files VALUES ('b','SKILL.md','upload',6,SHA2('upload',256),420,NOW());
SQL
up plan >plan
grep -q 042_run_artifacts_content_mediumtext.sql plan
grep -q 042_skill_bodies_to_files.sql plan
upgrade_database
up check
expect 2 "SELECT COUNT(*) FROM loopforge_upgrade_history WHERE script LIKE '042\_%' AND attempts=1 AND state='applied';"
expect native "SELECT JSON_UNQUOTE(JSON_EXTRACT(payload,'$.driver')) FROM sandboxes WHERE id='native-old';"
expect '原文' 'SELECT reply FROM bot_interactions;'
upgrade_mysql <<< "INSERT INTO bot_interactions (id,reply) VALUES ('new','👋');"
expect 1 "SELECT COUNT(*) FROM user_git_http_credentials WHERE user_id=1 AND token='test-only';"
expect 1 'SELECT COUNT(*) FROM user_git_http_credentials;'
expect 1 "SELECT COUNT(*) FROM sandboxes WHERE JSON_UNQUOTE(JSON_EXTRACT(payload,'$.dockerfile.content'))='FROM scratch';"
expect 'mediumtext/utf8mb4_bin/NO' "SELECT CONCAT_WS('/',data_type,collation_name,is_nullable) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='run_artifacts' AND column_name='content';"
expect 'old artifact' 'SELECT content FROM run_artifacts;'
expect '旧技能,upload' "SELECT GROUP_CONCAT(CONVERT(content USING utf8mb4) ORDER BY skill_id) FROM skill_files;"
expect 2 "SELECT COUNT(*) FROM skills WHERE JSON_CONTAINS_PATH(payload,'one','$.fileRefs') AND NOT JSON_CONTAINS_PATH(payload,'one','$.content');"
# Restore to a second empty schema and verify a table removed by 041.
mysql "${client[@]}" restored < .local/loopforge-before-041.*/loopforge.sql
[[ "$(mysql "${client[@]}" -NB restored -e 'SELECT name FROM dockerfiles;')" == Legacy ]]

# Existing credentials take precedence. No extra stop or backup on repeat.
upgrade_mysql <<< "UPDATE user_git_http_credentials SET token='new';"
upgrade_database
expect 'new' 'SELECT token FROM user_git_http_credentials;'
[[ "$(find .local -name loopforge.sql | wc -l | tr -d ' ')" == 1 ]]
# Keep legacy IM reception off until the operator finishes Bot maintenance.
upgrade_mysql <<< "INSERT INTO notification_bots(id,config_version,payload) VALUES ('legacy',0,JSON_OBJECT());"
if (upgrade_database) 2>error; then exit 1; fi
grep -q 'AGENTFLOW_BOT_WORKERS_ENABLED=false' error
AGENTFLOW_BOT_WORKERS_ENABLED=false upgrade_database 2>maintenance
grep -q 'Bot maintenance active' maintenance
expect 0 'SELECT config_version FROM notification_bots;'
upgrade_mysql <<< "UPDATE notification_bots SET config_version=1;"

# An intentional deletion must never cause a token to be re-created.
upgrade_mysql <<< 'DELETE FROM user_git_http_credentials;'
if (upgrade_database) 2>error; then exit 1; fi
grep -q 'intentional deletions' error
expect 0 'SELECT COUNT(*) FROM user_git_http_credentials;'
[[ "$(find .local -name loopforge.sql | wc -l | tr -d ' ')" == 1 ]]
upgrade_mysql <<'SQL'
UPDATE user_configs SET git_token=NULL WHERE user_id=1;
INSERT INTO skills (id,payload,updated_at) VALUES ('collision', JSON_OBJECT('content','inline'), NOW()),
  ('large', JSON_OBJECT('content', REPEAT('x',10485761)), NOW());
INSERT INTO skill_files VALUES ('collision','Skill.md','existing',8,SHA2('existing',256),420,NOW());
SQL
# A rejected batch must leave the source and uploaded bytes untouched.
if (upgrade_database) >output 2>error; then exit 1; fi
grep -q 'skill_md_path_collision' output
grep -q 'body_exceeds_10_mib' output
grep -q '042_skill_bodies_to_files.sql failed' error
expect running "SELECT state FROM loopforge_upgrade_history WHERE script='042_skill_bodies_to_files.sql';"
expect 0 'SELECT COUNT(*) FROM loopforge_upgrade_release;'
if up check >status; then exit 1; else [[ "$?" == 2 ]]; fi
expect inline "SELECT JSON_UNQUOTE(JSON_EXTRACT(payload,'$.content')) FROM skills WHERE id='collision';"
expect existing "SELECT content FROM skill_files WHERE skill_id='collision';"
expect 0 "SELECT COUNT(*) FROM skill_files WHERE skill_id='large';"
upgrade_mysql <<'SQL'
UPDATE skill_files SET path='SKILL.md' WHERE skill_id='collision';
UPDATE skills SET payload=JSON_OBJECT('content','shortened') WHERE id='large';
SQL
upgrade_database
expect existing "SELECT content FROM skill_files WHERE skill_id='collision';"
expect shortened "SELECT content FROM skill_files WHERE skill_id='large';"
echo 'PASS: empty, legacy, restore, repeat, Bot maintenance, Git deletion, skill collision, size limit and retry'
expect 'applied/3' "SELECT CONCAT(state,'/',attempts) FROM loopforge_upgrade_history WHERE script='042_skill_bodies_to_files.sql';"
# Dropping an extension column triggers targeted repair, never seed replay.
upgrade_mysql <<< 'ALTER TABLE run_logs DROP INDEX idx_run_logs_run_level, DROP COLUMN level;'
if up check >status; then exit 1; else [[ "$?" == 2 ]]; fi
upgrade_database
expect 1 "SELECT attempts FROM loopforge_upgrade_history WHERE script='seed/001_public_catalog.sql';"
expect 2 "SELECT attempts FROM loopforge_upgrade_history WHERE script='001_run_obs_generated_columns.sql';"
# The exact bytes of an applied script are immutable.
cp migrations/042_skill_bodies_to_files.sql original
echo '-- unexpected edit' >> migrations/042_skill_bodies_to_files.sql
if upgrade_database >output 2>error; then exit 1; fi
grep -q 'checksum mismatch' error
mv original migrations/042_skill_bodies_to_files.sql
touch migrations/099_unreviewed.sql
if up check >output 2>error; then exit 1; fi
grep -q 'Unclassified migrations' error
rm migrations/099_unreviewed.sql
# The startup check and other deployment hosts must observe a live lock.
upgrade_mysql >lock.log <<'SQL' &
SELECT GET_LOCK(SHA2(CONCAT('lf:upgrade:',DATABASE()),256),0);
DO SLEEP(2);
SQL
lock=$!
for _ in {1..50}; do
  [[ "$(upgrade_mysql <<< "SELECT IS_FREE_LOCK(SHA2(CONCAT('lf:upgrade:',DATABASE()),256));")" != 1 ]] && break
  sleep 0.05
done
if up check --lock-timeout 0 >output 2>error; then exit 1; fi
grep -q 'lock unavailable' error
wait "$lock"
up check
echo 'PASS: full names, history, checksum, unclassified SQL, partial schema repair and live lock contention'

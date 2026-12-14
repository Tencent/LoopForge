#!/usr/bin/env python3
"""Upgrade the deployment database before any API or worker process starts."""

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

from upgrade_mysql import Session, UpgradeError, backup, compose, docker

ROOT = Path(__file__).resolve().parents[1]
MIGRATIONS = ROOT / "migrations"
INVENTORY = "061_verify_runtime_schema.sql"
HISTORY = "057_upgrade_history.sql"
OBS = "001_run_obs_generated_columns.sql"
SANDBOX = "041_native_sandbox_inline_assets.sql"
SANDBOX_RECIPE = "069_before_sandbox_inline.sql"
GIT = "036_git_http_credentials.sql"
SKILLS = "042_skill_bodies_to_files.sql"
COLUMNS = (("run_telemetry", "adapter"), ("run_logs", "level"))
MANAGED = {"metadata", "pre", "columns", "catalog", "backfill"}


class Release:
    """Read one snapshot. Hash exactly the SQL bytes that will be executed."""

    def __init__(self):
        policy = (MIGRATIONS / "upgrade.list").read_bytes()
        digest = hashlib.sha256(policy)
        contract = (MIGRATIONS / "runtime-schema.txt").read_bytes()
        digest.update(contract)
        self.objects = {}
        for line in contract.decode().splitlines():
            table, *items = line.split()
            for item in items:
                name, _, definition = item.partition("=")
                self.objects[(table, name)] = definition
        if not self.objects:
            raise UpgradeError("Empty runtime schema contract.")
        self.scripts = {}
        self.hashes = {}
        self.phases = {}
        for line in policy.decode().splitlines():
            if line.startswith("#") or not line.strip():
                continue
            phase, _, name = line.partition(" ")
            if (phase not in MANAGED | {"review", "schema", "superseded", "verify"}
                    or (phase == "verify") != (name == INVENTORY)
                    or not re.fullmatch(r"(?:seed/)?[0-9]{3}_[a-z0-9_]+\.sql", name)
                    or name in self.phases):
                raise UpgradeError("Invalid or duplicate migration in upgrade.list: " + line)
            self.phases[name] = phase
            data = (MIGRATIONS / name).read_bytes()
            digest.update(data)
            if phase in MANAGED or phase == "verify":
                self.scripts[name] = data.decode()
                self.hashes[name] = hashlib.sha256(data).hexdigest()
        files = {path.relative_to(MIGRATIONS).as_posix() for path in MIGRATIONS.rglob("*.sql")}
        if files != set(self.phases):
            raise UpgradeError("Unclassified migrations: " + ", ".join(sorted(files ^ set(self.phases))))
        if INVENTORY not in self.scripts:
            raise UpgradeError("Missing runtime schema inspection.")
        self.digest = digest.hexdigest()


def exists(db, query, label):
    answer = db.sql("SELECT EXISTS (" + query + ");")
    if answer not in (["0"], ["1"]):
        raise UpgradeError("Could not inspect " + label)
    return answer == ["1"]


def inspect(db):
    tags = db.sql("""
SELECT 'sandbox' FROM information_schema.tables
 WHERE table_schema=DATABASE() AND table_type='BASE TABLE'
 AND table_name IN ('dockerfiles','environments') LIMIT 1;
SELECT 'existing' FROM information_schema.tables
 WHERE table_schema=DATABASE() AND table_type='BASE TABLE'
 AND table_name NOT IN ('loopforge_upgrade_history','loopforge_upgrade_release') LIMIT 1;
SELECT DISTINCT CASE
  WHEN table_name='user_configs' AND column_name='git_token' THEN 'tokens'
  WHEN table_name='user_git_http_credentials' THEN 'hosts'
  WHEN table_name='mr_delivery_states' THEN 'delivery'
  WHEN table_name='skills' THEN 'skills'
  WHEN table_name='skill_files' THEN 'files'
  WHEN table_name='notification_bots' AND column_name='config_version' THEN 'versioned'
  WHEN table_name='notification_bots' THEN 'bots'
  WHEN table_name='bot_user_bindings' AND column_name='config_id' THEN 'owned'
  WHEN table_name='bot_user_bindings' THEN 'bindings'
  WHEN table_name='run_artifacts' AND column_name='content' AND data_type='text' THEN 'artifacts'
  WHEN table_name='bot_interactions' AND character_set_name IN ('utf8','utf8mb3') THEN 'utf8mb3'
  WHEN table_name='bot_interactions' AND character_set_name IS NOT NULL THEN 'other-charset'
  WHEN table_name='assistant_sessions' AND column_name='source' THEN 'source'
  WHEN table_name='assistant_sessions' THEN 'sessions'
  ELSE table_name
END FROM information_schema.columns
WHERE table_schema=DATABASE() AND table_name IN
('user_configs','user_git_http_credentials','mr_delivery_states','skills','skill_files',
 'notification_bots','bot_user_bindings','run_artifacts','bot_interactions','sandboxes',
 'loopforge_upgrade_history','loopforge_upgrade_release','run_telemetry','run_logs',
 'assistant_sessions','schedule_job_executions','schedule_job_execution_stats');
SELECT 'checked';
""")
    if not tags or tags[-1] != "checked":
        raise UpgradeError("Incomplete database inspection.")
    return set(tags)


def pending_data(db, tags, workers):
    pending = []
    if "bots" in tags or "bindings" in tags:
        bots = "SELECT 1 FROM notification_bots"
        if "versioned" in tags:
            bots += " WHERE COALESCE(config_version,0)=0"
        bindings = "SELECT 1 FROM bot_user_bindings WHERE user_id>0"
        if "owned" in tags:
            bindings += " AND COALESCE(config_id,'')=''"
        if (("bots" in tags and exists(db, bots, "036_enterprise_im_channels.sql"))
                or ("bindings" in tags and exists(db, bindings, "037_bot_binding_ownership.sql"))):
            if workers:
                raise UpgradeError("Legacy Bots require AGENTFLOW_BOT_WORKERS_ENABLED=false. Review "
                                   "036_enterprise_im_channels.sql and 037_bot_binding_ownership.sql in docs/im-channels.md §2.")
            print("Bot maintenance active. Complete docs/im-channels.md §2 before enabling workers.", file=sys.stderr)
    if "utf8mb3" in tags:
        if "other-charset" in tags:
            raise UpgradeError("Mixed bot_interactions character sets. Review 009_bot_interactions_utf8mb4.sql.")
        pending.append("009_bot_interactions_utf8mb4.sql")
    if "sandboxes" in tags and exists(db, """
SELECT 1 FROM sandboxes WHERE JSON_UNQUOTE(JSON_EXTRACT(payload,'$.driver')) IN ('seatbelt','bwrap')""", "sandbox drivers"):
        pending.append("024_native_sandbox_driver.sql")
    if "tokens" in tags:
        query = """
SELECT 1 FROM user_configs c
WHERE COALESCE(TRIM(c.git_token), '') <> ''
  AND COALESCE(TRIM(c.gongfeng_refresh_token), '') = ''
  AND LOWER(TRIM(c.git_token)) NOT LIKE 'oauth2:%'
  AND LOWER(TRIM(c.git_token)) NOT LIKE 'private:%'"""
        if "hosts" in tags:
            query += " AND NOT EXISTS (SELECT 1 FROM user_git_http_credentials h WHERE h.user_id=c.user_id AND h.id=SHA2('github.com',256))"
        if exists(db, query, GIT):
            if "hosts" in tags:
                raise UpgradeError("Legacy GitHub tokens lack host entries. These could be intentional deletions. "
                                   "Review 036_git_http_credentials.sql in docs/deployment.md.")
            if "delivery" not in tags:
                raise UpgradeError("Missing mr_delivery_states required by " + GIT)
            pending.append(GIT)
    if "sandbox" in tags:
        if "sandboxes" in tags:
            pending.append(SANDBOX_RECIPE)
        pending.append(SANDBOX)
    if "artifacts" in tags:
        pending.append("042_run_artifacts_content_mediumtext.sql")
    if "skills" in tags and exists(db, """
SELECT 1 FROM skills WHERE JSON_TYPE(JSON_EXTRACT(payload, '$.content'))='STRING'
AND OCTET_LENGTH(JSON_UNQUOTE(JSON_EXTRACT(payload, '$.content')))>0""", SKILLS):
        if "files" not in tags:
            raise UpgradeError("Missing skill_files for " + SKILLS + ". See docs/upgrade-runtime.zh-CN.md.")
        pending.append(SKILLS)
    return pending


def review(db, tags):
    if "sessions" in tags:
        query = "SELECT 1 FROM assistant_sessions"
        if "source" in tags:
            query += " WHERE COALESCE(source,'')=''"
        if exists(db, query, "021_assistant_session_sources.sql"):
            print("REVIEW 021_assistant_session_sources.sql affects retention. No conversation was reclassified.")
    if "schedule_job_executions" in tags:
        query = """SELECT 1 FROM (SELECT job_id, DATE_FORMAT(started_at,'%Y-%m-%d %H:00:00') AS hour_start,
COUNT(*) AS finished FROM schedule_job_executions WHERE started_at>=UTC_TIMESTAMP()-INTERVAL 30 DAY
AND COALESCE(status,'') NOT IN ('','running') GROUP BY job_id,hour_start) r"""
        if "schedule_job_execution_stats" in tags:
            query += """ LEFT JOIN schedule_job_execution_stats s ON s.job_id=r.job_id
AND s.bucket_hour=r.hour_start WHERE s.job_id IS NULL OR s.finished<r.finished"""
        if exists(db, query, "039_schedule_execution_legacy_stats.sql"):
            print("REVIEW 039_schedule_execution_legacy_stats.sql requires reconciliation. No usage was estimated.")


def schema_gaps(db, release):
    """Compare model metadata with physical objects, never with migration history alone."""
    rows = db.sql(release.scripts[INVENTORY])
    if not rows or rows[-1] != "inventory-complete":
        raise UpgradeError("Incomplete runtime schema inspection.")
    found = {}
    tables = set()
    for row in rows[:-1]:
        table, item = row.split("\t")
        name, _, definition = item.partition("=")
        tables.add(table)
        found[(table, name)] = definition
    missing = set()
    for key, expected in release.objects.items():
        table, name = key
        label = table + "." + name
        if table not in tables:
            missing.add(table)
        elif key not in found and name != "@primary":
            missing.add(label)
        elif found.get(key) != expected:
            raise UpgradeError(f"Incompatible key {label}. Review its columns and uniqueness before retrying. "
                               "Existing keys are never rewritten automatically.")
    return sorted(missing)


def missing_columns(db):
    missing = []
    for table, column in COLUMNS:
        label = table + "." + column
        rows = db.sql(f"""SELECT IF(extra LIKE '%STORED GENERATED%' AND generation_expression LIKE '%payload%'
AND EXISTS (SELECT 1 FROM information_schema.statistics WHERE table_schema=DATABASE()
 AND table_name='{table}' AND index_name='idx_{table}_run_{column}' AND column_name='{column}' AND seq_in_index=2),
'valid','unexpected') FROM information_schema.columns WHERE table_schema=DATABASE()
AND table_name='{table}' AND column_name='{column}';""")
        if not rows:
            missing.append((table, column))
        elif rows != ["valid"]:
            raise UpgradeError(f"Could not inspect {label} or its generated column/index differs. Review migrations/{OBS}.")
    return missing


def history(db, release, tags):
    status = {}
    if "loopforge_upgrade_history" in tags:
        for row in db.sql("SELECT script,sha256,state FROM loopforge_upgrade_history;"):
            name, digest, state = row.split("\t")
            if name not in release.hashes or release.hashes[name] != digest:
                raise UpgradeError("Migration checksum mismatch or unknown script: " + name + ". Restore the released SQL.")
            if state not in ("applied", "running"):
                raise UpgradeError("Unrecognized migration state: " + name)
            status[name] = state
    return status


def current(db, release, tags):
    return ("loopforge_upgrade_release" in tags and
            db.sql("SELECT manifest_sha256 FROM loopforge_upgrade_release WHERE id=1;") == [release.digest])


def record(db, release, name, work):
    digest = release.hashes[name]
    db.sql(f"""INSERT INTO loopforge_upgrade_history(script,sha256,state,started_at)
VALUES ('{name}','{digest}','running',UTC_TIMESTAMP(6))
ON DUPLICATE KEY UPDATE state='running',attempts=attempts+1,started_at=UTC_TIMESTAMP(6),applied_at=NULL;""")
    try:
        work()
    except UpgradeError as exc:
        label = "Sandbox migration 041" if name == SANDBOX else "migrations/" + name
        raise UpgradeError(label + " failed. " + str(exc)) from exc
    db.sql(f"""UPDATE loopforge_upgrade_history SET state='applied',applied_at=UTC_TIMESTAMP(6)
WHERE script='{name}' AND sha256='{digest}' AND state='running';""")
    print("Applied sandbox migration 041." if name == SANDBOX else "Verified migrations/" + name)


def apply_columns(db, release):
    for table, column in missing_columns(db):
        match = re.search(r"ALTER TABLE " + table + r"\b.*?;", release.scripts[OBS], re.S)
        if not match:
            raise UpgradeError("Missing generated column definition for " + table)
        db.sql(match.group())
        print(f"Installed: {table}.{column}")
    if missing_columns(db):
        raise UpgradeError("Generated column verification failed.")


def stop_compose():
    subprocess.run(compose("stop", "platform"), check=True)
    running = subprocess.check_output(compose("ps", "--all", "--status", "running", "--status",
                                              "restarting", "--status", "paused", "--services", "platform"))
    if running.strip():
        raise UpgradeError("Stop the platform with ./start.sh stop platform. Keep MySQL running.")


def baseline(args):
    # The existing administration command opens the target release's store
    # without launching API, jobs, workers or the scheduler.
    cmd = ([str(args.binary.resolve())] if args.binary else
           compose("run", "--rm", "--no-deps", "--pull", "never", "platform"))
    subprocess.run(cmd + ["-credential-action", "status"], stdout=subprocess.DEVNULL, check=True)


def provision_dev_admin():
    with open(".local/admin-password", "rb") as password:
        subprocess.run([".local/bin/loopforge-account", "-user", "admin", "-admin"], stdin=password, check=True)


def run(db, release, args):
    tags = inspect(db)
    status = history(db, release, tags)
    data = pending_data(db, tags, args.workers)
    if args.action == "plan" or not status:
        review(db, tags)
    required = [name for name, phase in release.phases.items() if phase in ("metadata", "columns", "catalog", "backfill")]
    todo = [name for name in required if status.get(name) != "applied"]
    if OBS not in todo and missing_columns(db):
        todo.insert(0, OBS)
    unfinished = [name for name, state in status.items() if state == "running" and release.phases[name] == "pre"]
    same_release = current(db, release, tags)
    gaps = schema_gaps(db, release) if same_release else []
    ready = not (data or todo or unfinished or gaps) and same_release
    if ready:
        if args.dev_admin:
            provision_dev_admin()
        print("Database verified. No pending migrations.")
        return 0
    print("Pending database migrations:")
    if gaps:
        print("  Missing runtime objects: " + ", ".join(gaps[:20]) + (" ..." if len(gaps) > 20 else ""))
    for name in dict.fromkeys(data + unfinished + todo):
        print("  migrations/" + name)
    if args.action != "apply":
        print("Upgrade required. Run the deployment upgrade before releasing traffic.")
        return 2 if args.action == "check" else 0

    if "existing" in tags:
        # Resume the previous container only on a pre-write failure. Once
        # the release marker is invalidated an old writer cannot safely run.
        resume = False
        if args.compose:
            resume = bool(subprocess.check_output(compose(
                "ps", "--status", "running", "--services", "platform")).strip())
            stop_compose()
        try:
            if args.compose and pending_data(db, inspect(db), args.workers) != data:
                raise UpgradeError("Pending migrations changed while stopping. Retry with all writers stopped.")
            backup(args.compose, "041" if SANDBOX in data else "upgrade", args.backup_dir)
        except Exception:
            if resume:
                subprocess.run(compose("start", "platform"), check=True)
            raise
    db.sql(release.scripts[HISTORY])
    db.sql("DELETE FROM loopforge_upgrade_release WHERE id=1;")
    if HISTORY in todo:
        record(db, release, HISTORY, lambda: db.sql("SELECT id FROM loopforge_upgrade_release LIMIT 0;"))

    for name in dict.fromkeys(data + unfinished):
        def apply_data():
            # An interrupted attempt can have committed the DDL already.
            if name in data:
                db.sql(release.scripts[name])
            if name != SANDBOX_RECIPE and name in pending_data(db, inspect(db), args.workers):
                raise UpgradeError("Database still needs migrations/" + name)
        record(db, release, name, apply_data)

    baseline(args)
    gaps = schema_gaps(db, release)
    if gaps:
        raise UpgradeError("Incomplete runtime schema after additive DDL: " + ", ".join(gaps[:20]))
    if args.dev_admin:
        provision_dev_admin()
    if OBS in todo:
        record(db, release, OBS, lambda: apply_columns(db, release))
    for name in todo:
        if release.phases[name] != "catalog":
            continue

        def apply_catalog():
            db.sql(release.scripts[name])
            # INSERT IGNORE also ignores some constraint violations. Verify
            # starter records on a clean install without reviving deleted
            # projects or templates on a subsequent release.
            if "existing" not in tags and name.startswith("seed/"):
                checks = {
                    "seed/001_public_catalog.sql": """SELECT 1 FROM sandboxes WHERE id='generic-docker'
AND EXISTS (SELECT 1 FROM rules WHERE id='public-engineering')
AND EXISTS (SELECT 1 FROM workflows WHERE id='welcome-workflow')
AND EXISTS (SELECT 1 FROM agents WHERE id='baseline-align-resolver')
AND 4=(SELECT COUNT(*) FROM generic_templates WHERE id IN ('generic-backend-delivery',
'generic-frontend-delivery','issue-fix-production','generic-product-delivery'))""",
                    "seed/002_welcome_project.sql": "SELECT 1 FROM projects WHERE id='welcome'",
                }
                if name in checks and not exists(db, checks[name], name):
                    raise UpgradeError("Missing starter catalog rows.")

        record(db, release, name, apply_catalog)

    # The schema and seeds must both exist before idempotent data repairs.
    # Record each script separately, including an interrupted DML attempt.
    for name in todo:
        if release.phases[name] == "backfill":
            record(db, release, name, lambda: db.sql(release.scripts[name]))

    tags = inspect(db)
    final = history(db, release, tags)
    if (pending_data(db, tags, args.workers) or missing_columns(db)
            or any(final.get(name) != "applied" for name in required + data + unfinished)):
        raise UpgradeError("Database verification failed. Keep writers stopped and retry.")
    db.sql(f"""INSERT INTO loopforge_upgrade_release(id,manifest_sha256,verified_at)
VALUES(1,'{release.digest}',UTC_TIMESTAMP(6));""")
    if not current(db, release, tags):
        raise UpgradeError("Could not verify the release marker.")
    print("Database upgrade verified.")
    return 0


def compose_target(args):
    config = json.loads(subprocess.check_output(compose("config", "--format", "json", "platform")))
    platform = config["services"]["platform"]
    if not args.binary:
        label = subprocess.check_output(docker("image", "inspect", "--format",
                                               '{{index .Config.Labels "io.loopforge.sandbox-catalog"}}',
                                               platform["image"])).strip()
        if label != b"inline":
            raise UpgradeError("Image lacks inline catalog support. Check the target release before upgrading.")
    env = platform.get("environment", {})
    if not re.fullmatch(r"loopforge:.*@tcp\(mysql:3306\)/loopforge", env.get("AGENTFLOW_MYSQL_DSN", "")):
        raise UpgradeError("Compose points to another database. Use the native upgrade with the target DSN.")
    args.workers = str(env.get("AGENTFLOW_BOT_WORKERS_ENABLED", "true")).lower() != "false"
    if args.binary:
        # Local source development connects to the port published by this same Compose project.
        port = subprocess.check_output(compose("port", "mysql", "3306")).decode().strip().split(":")[-1]
        expected = env["AGENTFLOW_MYSQL_DSN"].replace("@tcp(mysql:3306)", "@tcp(127.0.0.1:" + port + ")")
        if os.getenv("AGENTFLOW_MYSQL_DSN") != expected or not args.writers_stopped:
            raise UpgradeError("Check the published development database port and stop native writers before applying.")


def standalone(db, release, args):
    tags = inspect(db)
    history(db, release, tags)
    name = SANDBOX if args.action == "sandbox" else OBS
    if name == SANDBOX:
        if "sandbox" not in tags:
            print("No legacy sandbox tables.")
            return
    elif not missing_columns(db):
        print("Generated columns and indexes already installed.")
        return
    backup(True, "041" if name == SANDBOX else "columns", args.backup_dir)
    db.sql(release.scripts[HISTORY])
    db.sql("DELETE FROM loopforge_upgrade_release WHERE id=1;")

    if name == SANDBOX and "sandboxes" in tags:
        record(db, release, SANDBOX_RECIPE, lambda: db.sql(release.scripts[SANDBOX_RECIPE]))

    def work():
        if name == OBS:
            apply_columns(db, release)
        else:
            db.sql(release.scripts[name])
            if "sandbox" in inspect(db):
                raise UpgradeError("Legacy sandbox tables remain.")

    record(db, release, name, work)
    print("Run ./start.sh before starting the upgraded platform.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("plan", "check", "apply", "sandbox", "columns"))
    parser.add_argument("--compose", action="store_true", help="use the local Compose database")
    parser.add_argument("--binary", type=Path, help="target platform executable, required for native apply")
    parser.add_argument("--writers-stopped", action="store_true", help="confirm all API and worker replicas are stopped")
    parser.add_argument("--backup-dir", type=Path, default=Path(".local"))
    parser.add_argument("--lock-timeout", type=int, default=30)
    parser.add_argument("--dev-admin", action="store_true", help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.action in ("sandbox", "columns") and not args.compose:
        parser.error("standalone maintenance requires --compose")
    if args.dev_admin and (not args.compose or not args.binary or args.action != "apply"):
        parser.error("the local admin can only be provisioned in source development")
    if not 0 <= args.lock_timeout <= 3600:
        parser.error("use a lock timeout between 0 and 3600 seconds")
    if args.action == "apply" and not args.compose and not (args.binary and args.writers_stopped):
        parser.error("native apply requires --writers-stopped and --binary")
    if args.binary and (not args.binary.is_file() or not os.access(args.binary, os.X_OK)):
        parser.error("target platform binary does not exist or is not executable")
    args.workers = os.getenv("AGENTFLOW_BOT_WORKERS_ENABLED", "true").lower() != "false"
    release = Release()
    if args.compose:
        compose_target(args)
    with Session(args.compose, args.lock_timeout) as db:
        if args.action in ("sandbox", "columns"):
            if subprocess.check_output(compose("ps", "--all", "--status", "running", "--status",
                                               "restarting", "--status", "paused", "--services", "platform")).strip():
                raise UpgradeError("Stop the platform with ./start.sh stop platform. Keep MySQL running.")
            return standalone(db, release, args)
        return run(db, release, args)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (UpgradeError, OSError, subprocess.CalledProcessError) as error:
        print("Upgrade stopped: " + str(error), file=sys.stderr)
        sys.exit(1)

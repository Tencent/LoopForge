"""Line-oriented fake mysql process for installer transport tests only."""

import os
import re
import sys
from pathlib import Path

log = Path(os.environ["MOCK_SQL_LOG"])
history = {}
marker = ""
columns = set()
schema = set(os.getenv("MOCK_SCHEMA", "").splitlines())
if os.getenv("MOCK_LEGACY_SANDBOX_TABLES", "0") != "0":
    schema.add("sandbox")
existing = bool(schema)
ledger = False


def respond(query):
    global ledger, marker
    if "GET_LOCK(" in query:
        print("1")
    elif "SELECT 'checked';" in query:
        if existing:
            print("existing")
        if ledger:
            print("loopforge_upgrade_history\nloopforge_upgrade_release")
        for tag in sorted(schema):
            print(tag)
        print("checked")
    elif "SELECT 'inventory-complete';" in query:
        for line in (Path(__file__).parent / "migrations/runtime-schema.txt").read_text().splitlines():
            table, *items = line.split()
            for item in items:
                if table + "." + item != os.getenv("MOCK_MISSING_OBJECT"):
                    print(table, item, sep="\t")
        print("inventory-complete")
    elif query.startswith("SELECT EXISTS ("):
        print(os.getenv("MOCK_LEGACY_ROWS", "1"))
    elif query.startswith("SELECT IF(extra"):
        count = os.getenv("MOCK_COLUMN_COUNT", "1")
        table = "run_logs" if "run_logs" in query else "run_telemetry"
        if count != "0" or table in columns:
            print("valid" if count != "?" else "?")
    elif "CREATE TABLE IF NOT EXISTS loopforge_upgrade_history" in query:
        ledger = True
    elif query.startswith("INSERT INTO loopforge_upgrade_history"):
        name, digest = re.search(r"VALUES \('([^']+)','(\w+)'", query).groups()
        history[name] = (digest, "running")
    elif query.startswith("UPDATE loopforge_upgrade_history"):
        name = re.search(r"WHERE script='([^']+)'", query).group(1)
        history[name] = (history[name][0], "applied")
    elif query.startswith("SELECT script,sha256,state"):
        for name, (digest, state) in history.items():
            print(name, digest, state, sep="\t")
    elif query.startswith("INSERT INTO loopforge_upgrade_release"):
        marker = re.search(r"VALUES\(1,'(\w+)'", query).group(1)
    elif query.startswith("SELECT manifest_sha256") and marker:
        print(marker)
    elif query.startswith("ALTER TABLE run_"):
        columns.add(query.split()[2])
    elif not os.getenv("MOCK_CHECK_FAILURE"):
        if "DROP TABLE IF EXISTS dockerfiles, environments;" in query:
            if os.getenv("MOCK_SANDBOX_MIGRATION_FAILURE") == "1":
                sys.exit(1)
            schema.discard("sandbox")
        if "ALTER TABLE bot_interactions" in query:
            schema.discard("utf8mb3")
        if "INSERT INTO user_git_http_credentials" in query:
            schema.discard("tokens")
        if "SET @loopforge_artifact_ddl" in query:
            schema.discard("artifacts")
        if "remaining_inline_skill_bodies" in query:
            schema.discard("skills")


lines = []
for line in sys.stdin:
    match = re.fullmatch(r"SELECT '(lf_result_[a-f0-9]+)';\n", line)
    if not match:
        lines.append(line)
        continue
    sql = "".join(lines).strip()
    lines.clear()
    with log.open("a") as out:
        print(sql, file=out)
    respond(sql)
    print(match.group(1), flush=True)

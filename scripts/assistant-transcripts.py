#!/usr/bin/env python3
"""Offline, resumable assistant transcript cutover. No passwords in argv."""

import argparse
import json
import re
import subprocess
import sys
from pathlib import Path

from upgrade_mysql import Session, UpgradeError, backup

SQL_FILE = Path(__file__).resolve().parents[1] / "migrations/058_assistant_transcript.sql"
parts = re.split(r"^-- step (\w+)\n", SQL_FILE.read_text(), flags=re.M)
SQL = dict(zip(parts[1::2], parts[2::2]))


def hex_value(data):
    return "CONVERT(UNHEX('%s') USING utf8mb4)" % data.encode().hex()


def enumerate_sessions(db):
    # The ID is always transported in hex, never interpolated as text.
    cursor = ""
    while True:
        where = " WHERE id>_utf8mb4 X'%s'" % cursor if cursor else ""
        page = db.sql("SELECT HEX(id),user_id FROM assistant_sessions" + where + " ORDER BY id LIMIT 100;")
        if not page:
            return
        for line in page:
            cursor, owner = line.split("\t")
            if not re.fullmatch("[0-9A-F]+", cursor) or int(owner) <= 0:
                raise UpgradeError("Invalid session owner or ID.")
            yield cursor, int(owner)


def inspect(db):
    rows = db.sql(SQL["inspect"])
    if len(rows) != 1:
        raise UpgradeError("Session disappeared or owner changed.")
    mode, count, valid, participants, shared = rows[0].split("\t")
    if valid != "1" or not count.isdigit() or mode not in ("rows", "dual"):
        raise UpgradeError("Invalid session metadata or incompatible format.")
    return mode, int(count), participants == "1", shared == "1"


def matches(db, count):
    return db.sql(SQL["verify"]) == [f"{count}\t0"]


def verify(db, count):
    if not matches(db, count):
        raise UpgradeError("Invalid message count, order, digest, or body.")


def participants(db, shared, owner):
    authors, unknown = {}, False
    for line in db.sql(SQL["authors"]):
        author, name = line.split("\t")
        actor = int(author) or (0 if shared else owner)
        if actor <= 0:
            unknown = True
        else:
            authors.setdefault(actor, {"id": actor, "name": bytes.fromhex(name).decode()})
    db.sql("SET @authors=%s,@unknown='%s';" % (
        hex_value(json.dumps(list(authors.values()), ensure_ascii=False)), json.dumps(unknown)))
    db.sql(SQL["participants"])


def process(db, action, key, owner):
    readonly = action in ("check", "preflight")
    lock = "" if readonly else " FOR UPDATE"
    db.sql("START TRANSACTION; SET @sid=(SELECT id FROM assistant_sessions WHERE id=_utf8mb4 X'%s'), @owner=%d, @op='%s';"
           % (key, owner, action))
    if db.sql("SELECT 1 FROM assistant_sessions WHERE id=@sid AND user_id=@owner" + lock + ";") != ["1"]:
        raise UpgradeError("Session changed during maintenance.")
    mode, count, cached, shared = inspect(db)
    db.sql("SET @expected=%d;" % count)
    # Preflight all authoritative rows before the first write. A legacy
    # session may not have any synchronized message rows yet.
    if action == "preflight" and mode == "dual":
        db.sql("COMMIT;")
        return mode, count
    # Prefer existing synchronized bytes (including Go JSON key order).
    # Only a dual array can supply a missing or stale copy.
    rebuild = action == "backfill" and mode == "dual"
    if action == "cutover" and mode == "dual":
        rebuild = not matches(db, count)
    elif not rebuild:
        verify(db, count)
    if rebuild:
        db.sql("SET @op='backfill';")
        db.sql(SQL["backfill"])
        verify(db, count)
    if action in ("promote", "cutover") and mode == "dual":
        db.sql("SET @op='promote';")
        if not cached:
            participants(db, shared, owner)
        db.sql(SQL["promote"])
        mode = "rows"
    elif action == "rollback" and mode == "rows":
        db.sql(SQL["rollback"])
        mode = "dual"
    if not readonly:
        now, length, _, _ = inspect(db)
        if (now, length) != (mode, count):
            raise UpgradeError("Transcript mode or length changed unexpectedly.")
        verify(db, count)
    db.sql("COMMIT;")
    return mode, count


def run(db, action):
    totals = {"rows": 0, "dual": 0, "messages": 0}
    for index, (key, owner) in enumerate(enumerate_sessions(db), 1):
        try:
            mode, count = process(db, action, key, owner)
        except (ValueError, UpgradeError) as exc:
            # One non-reconnecting connection. Closing it rolls back the open
            # transaction even when MySQL failed before returning a marker.
            raise UpgradeError(f"Session #{index} (hex ID {key}) failed. {exc}") from exc
        totals[mode] += 1
        totals["messages"] += count
    print(action, json.dumps(totals, sort_keys=True))
    return totals


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["check", "backfill", "promote", "cutover", "rollback"])
    parser.add_argument("--compose", action="store_true")
    parser.add_argument("--writers-stopped", action="store_true")
    parser.add_argument("--backup-dir", type=Path)
    opts = parser.parse_args()
    if opts.action != "check" and not (opts.writers_stopped and opts.backup_dir):
        parser.error("Stop all writers first. Supply --writers-stopped and --backup-dir.")
    with Session(opts.compose, 15) as db:
        if db.sql("SELECT EXISTS(SELECT 1 FROM assistant_messages m LEFT JOIN assistant_sessions s "
                  "ON s.id=m.session_id WHERE s.id IS NULL);") != ["0"]:
            raise UpgradeError("Orphaned message rows need review before maintenance.")
        if opts.action != "check":
            if db.sql("SELECT EXISTS(SELECT 1 FROM assistant_generations WHERE status='running');") != ["0"]:
                raise UpgradeError("Active generations must finish first.")
            initial = run(db, "preflight" if opts.action in ("backfill", "cutover") else "check")
            backup(opts.compose, "assistant-" + opts.action, opts.backup_dir)
        result = run(db, opts.action)
        if opts.action != "check":
            if (initial["messages"] != result["messages"]
                    or initial["dual"] + initial["rows"] != result["dual"] + result["rows"]
                    or (opts.action == "cutover" and result["dual"])
                    or run(db, "check") != result):
                raise UpgradeError("Final verification failed. Keep writers stopped.")


if __name__ == "__main__":
    try:
        main()
    except (UpgradeError, OSError, subprocess.SubprocessError, ValueError) as error:
        sys.exit(str(error))

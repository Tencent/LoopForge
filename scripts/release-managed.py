#!/usr/bin/env python3
"""Release a complete group of API/worker replicas against managed MySQL.

The controller owns the deployment. A failed drain, backup, migration or
verification never starts writers. A second release cannot interleave stops and
starts with the first. The separate SQL upgrade lock still protects other paths.
"""

import argparse
import os
import subprocess
import sys
import time
from pathlib import Path

from upgrade_mysql import Session, UpgradeError

UPGRADE = Path(__file__).resolve().with_name("upgrade-db.py")
LOCK = "SHA2(CONCAT('lf:rollout:',DATABASE()),256)"


class ReleaseLock(Session):
    def __enter__(self):
        super().__enter__()
        try:
            if self.sql("SELECT GET_LOCK(" + LOCK + ",0);") != ["1"]:
                raise UpgradeError("Another deployment is in progress.")
            # Let the migration subprocess own the SQL lock during apply.
            if self.sql("SELECT RELEASE_LOCK(SHA2(CONCAT('lf:upgrade:',DATABASE()),256));") != ["1"]:
                raise UpgradeError("Lost the database lock before preflight.")
            return self
        except BaseException:
            self.close()
            raise

    def verify(self):
        if self.sql("SELECT IS_USED_LOCK(" + LOCK + ")=CONNECTION_ID();") != ["1"]:
            raise UpgradeError("Deployment connection lost. Keep writers stopped.")

    def active(self):
        if not self.sql("SELECT 1 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='engine_instances';"):
            return False
        return bool(self.sql("SELECT 1 FROM engine_instances WHERE lease_until>UTC_TIMESTAMP(6) LIMIT 1;"))


def release(lock, control, migrate, timeout):
    control("preflight")
    migrate("plan")
    lock.verify()
    control("drain")
    deadline = time.monotonic() + timeout
    while True:
        lock.verify()
        count = control("writers")
        if not count.isdecimal():
            raise UpgradeError("Controller must return the number of running or starting writers.")
        if int(count) == 0 and not lock.active():
            break
        if time.monotonic() >= deadline:
            raise UpgradeError("Drain timeout. No schema changes made.")
        time.sleep(1)
    migrate("apply")
    migrate("check")
    lock.verify()
    if control("writers") != "0" or lock.active():
        raise UpgradeError("A writer returned during migration. Check the deployment before restarting.")
    control("start")
    control("ready")


def executable(value):
    path = Path(value).resolve()
    if not path.is_file() or not os.access(path, os.X_OK):
        raise argparse.ArgumentTypeError("expected an executable file")
    return path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=executable)
    parser.add_argument("--controller", required=True, type=executable)
    parser.add_argument("--backup-dir", required=True, type=Path)
    parser.add_argument("--timeout", type=int, default=300)
    args = parser.parse_args()
    if not 1 <= args.timeout <= 3600:
        parser.error("--timeout must be between 1 and 3600 seconds")

    def control(step):
        env = {key: value for key, value in os.environ.items()
               if not key.startswith("AGENTFLOW_") and key != "MYSQL_PWD"}
        proc = subprocess.run([args.controller, step, args.binary], env=env, check=True,
                              timeout=args.timeout, stdout=subprocess.PIPE if step == "writers" else None)
        return proc.stdout.decode("ascii").strip() if proc.stdout is not None else ""

    def migrate(action):
        command = [sys.executable, UPGRADE, action]
        if action == "apply":
            command.extend(["--writers-stopped", "--binary", args.binary, "--backup-dir", args.backup_dir])
        subprocess.run(command, check=True)

    with ReleaseLock(False, 0) as lock:
        release(lock, control, migrate, args.timeout)


if __name__ == "__main__":
    try:
        main()
    except (UpgradeError, OSError, UnicodeError, subprocess.SubprocessError) as error:
        print("Deployment stopped:", error, file=sys.stderr)
        sys.exit(1)

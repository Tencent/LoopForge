#!/usr/bin/env python3
"""Start the only writer of a native LoopForge installation, after upgrade.

All starts of this installation must use the same private state directory.
For multiple services or hosts, use a separate upgrade job and check gate.
"""

import argparse
import fcntl
import os
import subprocess
import sys
from pathlib import Path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--state-dir", type=Path, required=True,
                        help="persistent directory shared by every start of this single instance")
    parser.add_argument("binary", type=Path)
    parser.add_argument("arguments", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    binary = args.binary.resolve(strict=True)
    if not binary.is_file() or not os.access(binary, os.X_OK):
        parser.error("platform binary is not executable")
    if not os.getenv("AGENTFLOW_MYSQL_DSN"):
        parser.error("export AGENTFLOW_MYSQL_DSN before starting")
    state = args.state_dir.resolve()
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    lock = os.open(state / "platform.lock", os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW, 0o600)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        parser.error("another platform process is upgrading or serving this installation")
    # Keep the lock over exec and for the platform lifetime. The supervisor
    # retains the platform PID and SIGTERM reaches its normal drain handler.
    db = [sys.executable, str(Path(__file__).resolve().with_name("upgrade-db.py"))]
    subprocess.run(db + ["apply", "--binary", str(binary), "--writers-stopped",
                         "--backup-dir", str(state / "backups")], check=True)
    os.set_inheritable(lock, True)
    os.execv(binary, [str(binary), *args.arguments])


if __name__ == "__main__":
    try:
        main()
    except (OSError, subprocess.CalledProcessError) as error:
        print("Startup stopped: " + str(error), file=sys.stderr)
        sys.exit(1)

#!/usr/bin/env python3
"""Check SQL migration numbers added since the pull request base commit."""

import argparse
from pathlib import PurePosixPath
import re
import subprocess
import sys


MIGRATION_NAME = re.compile(r"([0-9]{3})_.+\.sql")


def migration_paths(*git_args):
    output = subprocess.check_output(["git", *git_args]).decode("utf-8", errors="surrogateescape")
    for name in output.split("\0"):
        path = PurePosixPath(name)
        if path.parent == PurePosixPath("migrations") and path.suffix.lower() == ".sql":
            yield path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("base", help="Full SHA of the target branch commit")
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9a-f]{40}", args.base):
        parser.error("base must be a full lowercase commit SHA")

    baseline = migration_paths("ls-tree", "-r", "--name-only", "-z", args.base, "--", "migrations/")
    numbers = (int(match[1]) for path in baseline if (match := MIGRATION_NAME.fullmatch(path.name)))
    latest = max(numbers, default=-1)
    added = migration_paths(
        "diff", "--name-only", "--diff-filter=A", "--no-renames", "-z", args.base, "HEAD", "--", "migrations/",
    )
    used = {}
    errors = []
    for path in added:
        match = MIGRATION_NAME.fullmatch(path.name)
        if not match:
            errors.append(f"{str(path)!r} must be named NNN_description.sql")
            continue
        number = int(match[1])
        if number <= latest:
            errors.append(f"{path} must use a number greater than the base branch's {latest:03d}")
        if number in used:
            errors.append(f"{path} reuses migration number {number:03d} from {used[number]}")
        used[number] = path
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print("New platform migration numbers passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

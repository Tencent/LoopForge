#!/usr/bin/env python3
"""Read-only Go AST localization inventory; no translation service required."""
import argparse
import json
import pathlib
import subprocess

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", default=".")
    parser.add_argument("--go", default="go")
    parser.add_argument("--source-locale", default="zh")
    parser.add_argument("--target-locale", default="en")
    parser.add_argument("--source-pattern", default=r"\p{Han}",
                        help="Go regular expression, not language detection")
    parser.add_argument("--output", default=".local/backend-localization-audit.json")
    args = parser.parse_args()
    root = pathlib.Path(args.root).resolve()
    scanner = pathlib.Path(__file__).resolve().parent / "i18n-backend-audit/main.go"
    raw = subprocess.check_output(
        [args.go, "run", str(scanner), "--root", str(root),
         "--source-locale", args.source_locale, "--target-locale", args.target_locale,
         "--source-pattern", args.source_pattern],
        cwd=root,
    )
    report = json.loads(raw)
    output = pathlib.Path(args.output)
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
    print(f'{report["files"]} Go files, {len(report["records"])} candidate literal occurrences')

if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Merge a Go coverage profile and report it.

`go test ./... -coverpkg=...` writes one block per test package that exercised it, so the
same block appears several times: blocks are merged (counts summed) before computing
percentages, otherwise `go tool cover -func` totals are wrong.

    python3 scripts/coverage_report.py coverage.out \
        --merged coverage.merged.out --badge coverage-badge.json --min cmd/check=60

Prints a Markdown summary (for $GITHUB_STEP_SUMMARY) and exits 1 if a --min threshold fails.
"""

import argparse
import collections
import json
import pathlib
import sys

MODULE = "github.com/opt-nc/geol/v2/"


def parse(profile: pathlib.Path) -> tuple[str, dict[str, tuple[int, int]]]:
    lines = profile.read_text(encoding="utf-8").splitlines()
    mode = lines[0]
    blocks: dict[str, tuple[int, int]] = {}
    for line in lines[1:]:
        if not line.strip():
            continue
        block, statements, count = line.rsplit(" ", 2)
        known = blocks.get(block, (int(statements), 0))
        blocks[block] = (known[0], known[1] + int(count))
    return mode, blocks


def package_of(block: str) -> str:
    path = block.split(":", 1)[0].removeprefix(MODULE)
    return path.rsplit("/", 1)[0] if "/" in path else "."


def color(percent: float) -> str:
    if percent >= 80:
        return "brightgreen"
    if percent >= 60:
        return "green"
    if percent >= 40:
        return "yellow"
    if percent >= 20:
        return "orange"
    return "red"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("profile", type=pathlib.Path)
    parser.add_argument("--merged", type=pathlib.Path, help="write the merged profile here (for go tool cover -html)")
    parser.add_argument("--badge", type=pathlib.Path, help="write a shields.io endpoint JSON here")
    parser.add_argument("--min", action="append", default=[], metavar="PKG=PERCENT", help="minimum coverage for a package")
    args = parser.parse_args()

    mode, blocks = parse(args.profile)

    if args.merged:
        body = [f"{block} {statements} {count}" for block, (statements, count) in sorted(blocks.items())]
        args.merged.write_text("\n".join([mode, *body]) + "\n", encoding="utf-8")

    total = collections.Counter()
    covered = collections.Counter()
    for block, (statements, count) in blocks.items():
        pkg = package_of(block)
        total[pkg] += statements
        if count > 0:
            covered[pkg] += statements

    def percent(pkg: str | None = None) -> float:
        t = sum(total.values()) if pkg is None else total[pkg]
        c = sum(covered.values()) if pkg is None else covered[pkg]
        return 100 * c / t if t else 0.0

    overall = percent()
    print("## 🧪 Coverage\n")
    print(f"**Total: {overall:.1f} %** of {sum(total.values())} statements\n")
    print("| Package | Coverage | Statements |")
    print("|---|---:|---:|")
    for pkg in sorted(total, key=lambda p: (-percent(p), p)):
        print(f"| `{pkg}` | {percent(pkg):.1f} % | {covered[pkg]}/{total[pkg]} |")

    if args.badge:
        badge = {"schemaVersion": 1, "label": "coverage", "message": f"{overall:.1f}%", "color": color(overall)}
        args.badge.write_text(json.dumps(badge) + "\n", encoding="utf-8")

    failed = False
    for rule in args.min:
        pkg, _, minimum = rule.partition("=")
        if pkg not in total:
            print(f"\n❌ `{pkg}`: no coverage data", file=sys.stderr)
            failed = True
        elif percent(pkg) < float(minimum):
            print(f"\n❌ `{pkg}` coverage {percent(pkg):.1f} % is below {minimum} %")
            failed = True
        else:
            print(f"\n✅ `{pkg}` coverage {percent(pkg):.1f} % (minimum {minimum} %)")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())

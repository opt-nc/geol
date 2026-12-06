#!/usr/bin/env python3
"""Freeze a small extract of the endoflife.date API v1 into internal/testutil/testdata/api.

Unit tests never hit the network: they serve these files from an httptest.Server.
Run manually when fixtures need refreshing, then fix the tests that drift:

    python3 scripts/refresh_test_fixtures.py
"""

import json
import pathlib
import shutil
import tempfile
import time
import urllib.error
import urllib.request

API = "https://endoflife.date/api/v1/"
OUT = pathlib.Path(__file__).resolve().parent.parent / "internal" / "testutil" / "testdata" / "api"

# product -> release cycles fetched individually (products/<p>/releases/<v>)
PRODUCTS = {
    "postgresql": ["14", "17", "18"],
    "nodejs": ["20", "22", "24", "26"],
    "go": ["1.25", "1.27"],
    "dotnet": ["8", "9", "10"],
    "kubernetes": ["1.32"],
    "ubuntu": ["24.04"],
    "debian": ["13"],
    "ruby": ["4.0"],
}


DELAY_S = 0.5
RETRIES = 4


def fetch(path: str) -> dict:
    req = urllib.request.Request(API + path, headers={"User-Agent": "geol-test-fixtures"})
    for attempt in range(1, RETRIES + 1):
        time.sleep(DELAY_S)
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                return json.load(resp)
        except (urllib.error.URLError, ConnectionError) as err:
            if attempt == RETRIES:
                raise
            print(f"retrying {path} ({err})")
            time.sleep(DELAY_S * 2**attempt)
    raise AssertionError("unreachable")


def save(root: pathlib.Path, path: str, data: dict) -> None:
    target = root / f"{path}.json"
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    print(f"fetched {path}")


def main() -> None:
    # Build into a temporary directory so a failed run never leaves partial fixtures.
    with tempfile.TemporaryDirectory() as tmp:
        root = pathlib.Path(tmp)
        products = fetch("products")
        products["result"] = [p for p in products["result"] if p["name"] in PRODUCTS]
        products["total"] = len(products["result"])
        save(root, "products", products)

        for product, cycles in PRODUCTS.items():
            save(root, f"products/{product}", fetch(f"products/{product}"))
            for cycle in cycles:
                save(root, f"products/{product}/releases/{cycle}", fetch(f"products/{product}/releases/{cycle}"))

        shutil.rmtree(OUT, ignore_errors=True)
        shutil.copytree(root, OUT)
    print(f"fixtures written to {OUT}")


if __name__ == "__main__":
    main()

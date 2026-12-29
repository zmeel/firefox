#!/usr/bin/env python3
"""Controleert de huisregel: geen enkele functie is langer dan 20 regels."""

import re
import sys
from pathlib import Path

MAXIMUM_LINES = 20
ROOT = Path(__file__).resolve().parent.parent

# Functies in Go, JavaScript en shell eindigen op een accolade aan het
# begin van de regel. Dat maakt ze makkelijk te herkennen.
FUNCTION_START = re.compile(r"^(?:func .*\{|(?:async )?function .*\{|\w+\(\) \{)$")


def source_files():
    yield from ROOT.glob("gateway/*.go")
    yield from ROOT.glob("gateway/web/*.js")
    yield from ROOT.glob("tests/*.js")
    yield from ROOT.glob("firefox/scripts/*")


def functions_in(path):
    start = None
    for number, line in enumerate(path.read_text().splitlines(), 1):
        if FUNCTION_START.match(line):
            start = number
        elif line == "}" and start:
            yield start, number - start + 1
            start = None


def main():
    too_long = [
        f"{path.relative_to(ROOT)}:{start} heeft {length} regels"
        for path in source_files()
        for start, length in functions_in(path)
        if length > MAXIMUM_LINES
    ]
    print("\n".join(too_long) or "Alle functies zijn kort genoeg.")
    return 1 if too_long else 0


if __name__ == "__main__":
    sys.exit(main())

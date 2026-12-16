# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""A finite Cartesian product may have more instances than source nodes."""
import sys
from pathlib import Path

from native import run


def program(count):
    yield """// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

func pair<Source, Destination>() int32 {
    if Source is Destination {
        return 1
    }
    return 0
}

func matches<Source>() int32 {
    var total int32
"""
    for index in range(count):
        yield f"    total = total.wrap_add(pair<Source, Item{index}>())\n"
    yield "    return total\n}\n\n"
    for index in range(count):
        yield f"struct Item{index} {{\n    var id int32\n}}\n"
    yield "\nfunc main() int32 {\n    var total int32\n"
    for index in range(count):
        yield f"    total = total.wrap_add(matches<Item{index}>())\n"
    yield f"    return total == {count} ? 0 : 1\n}}\n"


def verify(compiler, work):
    source = work / "cartesian.atl"
    source.write_text("".join(program(100)), encoding="utf-8")
    run([compiler, "run", "-release", "-cache", work / "matrix-cache", source])


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

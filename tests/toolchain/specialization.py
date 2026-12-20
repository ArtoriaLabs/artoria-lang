# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""A finite Cartesian product may have more instances than source nodes."""
import sys
from pathlib import Path

from native import expect_status, run


def program(count):
    yield """// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

from std.generics import Any

@pure func pair<Source Any, Destination Any>() int32 {
	if Source is Destination {
		return 1
	}
	return 0
}

@pure func matches<Source Any>() int32 {
	var total int32
"""
    for index in range(count):
        yield f"\ttotal = unchecked(total + pair<Source, Item{index}>())\n"
    yield "\treturn total\n}\n\n"
    for index in range(count):
        yield f"struct Item{index} {{\n\tvar id int32\n}}\n"
    yield "\n@pure func main() int32 {\n\tvar total int32\n"
    for index in range(count):
        yield f"\ttotal = unchecked(total + matches<Item{index}>())\n"
    yield f"\treturn total == {count} ? 0 : 1\n}}\n"


def verify(compiler, work):
    source = work / "cartesian.atl"
    source.write_text("".join(program(100)), encoding="utf-8")
    run([compiler, "check", source])
    run([compiler, "run", "-release", "-cache", work / "matrix-cache", source])

    # Both specializations return in the conditional. Its successor
    # must still be diagnosed even though the condition depends on T.
    closed = work / "unreachable.atl"
    closed.write_text(
        """from std.generics import Any

@pure func choose<T Any>() int32 {
	if T is int32 {
		return 1
	} else {
		return 2
	}
	return 0
}

@pure func main() int32 {
	return choose<int32>()
}
""", encoding="utf-8")
    expect_status([compiler, "check", closed], 1)


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

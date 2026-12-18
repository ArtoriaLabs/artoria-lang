# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Cross-check optimization levels, SSA structure and verifier neutrality."""
import filecmp
from pathlib import Path
import re
import sys

from native import run


def fixture(count):
    yield """// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

from std.errors import CommonError

var ticks int64

func running() bool {
	return ticks < 7
}

func advance() {
	ticks = ticks.wrap_add(1)
}

func pump() {
	for running() {
		advance()
	}
}

struct Pair {
	var x, y int64
}

func read(n int64) Result<int64> {
	if n == 0 {
		return_err CommonError.NotFound
	}
	return n.wrap_mul(31)
}

func decode(seed int64) Result<int64> {
	var total Pair
"""
    for i in range(count):
        yield f"\tv{i} := read(seed.wrap_add({i}))?\n"
    yield "\tif seed > 2 {\n"
    for i in range(0, count, 3):
        yield f"\t\tv{i} = v{i}.wrap_mul(5)\n"
    yield "\t}\n"
    for i in range(count):
        key = "x" if i % 2 == 0 else "y"
        yield f"\ttotal.{key} = total.{key}.wrap_add(v{i})\n"
    yield """	return total.x.wrap_mul(7).wrap_sub(total.y)
}

func exercise() Result {
	pump()
	assert(ticks == 7)?
"""
    for seed in (1, 2, 3, 99):
        expected = sum((seed + i) * 31 * (5 if seed > 2 and i % 3 == 0 else 1)
                       * (7 if i % 2 == 0 else -1) for i in range(count))
        yield f"\tassert(decode({seed})? == {expected})?\n"
    yield f"""	if decode(-{count // 2}) is Result.Err(error) {{
		assert(error is CommonError.NotFound)?
		return
	}}
	assert(false)?
}}

func main() int32 {{
	if exercise() is Result.Err(error) {{
		return 1
	}}
	return 0
}}
"""


def check_joins(listing):
    # Match phi arguments to CFG edges, including duplicate destinations.
    carried_memory = False
    for section in listing.split("func ")[1:]:
        incoming = {}
        for line in section.splitlines():
            if " idom " in line:
                for edge, target in re.findall(r"\bedge(\d+)=b(\d+)", line):
                    incoming.setdefault(target, set()).add(edge)
        if "0" in incoming:
            raise AssertionError("function entry has predecessors")
        for block, kind, inputs in re.findall(r"\bb(\d+) v\d+ = phi (\S+)(.*)", section):
            supplied = re.findall(r"\bedge(\d+)=v\d+", inputs)
            if sorted(supplied) != sorted(incoming[block]):
                raise AssertionError(f"wrong predecessor set for b{block} {kind}")
            if kind == "memory.all" and len(supplied) > 1:
                carried_memory = True
    if not carried_memory:
        raise AssertionError("missing memory join across the loop")


def verify(compiler, work):
    directory = work / "optimizer"
    directory.mkdir(exist_ok=True)
    source = directory / "program.atl"
    source.write_text("".join(fixture(131)), encoding="utf-8", newline="\n")
    listing = directory / "program.ssa"
    original = directory / "original.o"
    verified = directory / "verified.o"
    binary = directory / ("app.exe" if sys.platform == "win32" else "app")
    for mode in ("-release", "-debug"):
        run([compiler, "ssa", mode, "-O0", "-o", listing, source])
        check_joins(listing.read_text(encoding="utf-8"))
        for level in ("-O0", "-O1", "-O2", "-O3", "-Os"):
            args = [compiler, "obj", mode, level]
            run([*args, "-o", original, source])
            run([*args, "-verify-ir", "-o", verified, source])
            if not filecmp.cmp(original, verified, shallow=False):
                raise AssertionError(f"{mode} {level} verification changed the object")
            run([compiler, "link", verified, compiler.parent / "runtime.o", binary])
            run([binary])
    print("Verified SSA joins, verifier neutrality and execution at all optimization levels")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

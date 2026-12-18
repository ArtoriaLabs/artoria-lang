# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Cross-check optimization levels, SSA structure and verifier neutrality."""
import filecmp
from pathlib import Path
import re
import struct
import sys

from native import expect_status, run


def word_types():
    for width in (8, 16, 32, 64):
        for signed in (False, True):
            yield f"{'int' if signed else 'uint'}{width}", width, signed


def arithmetic():
    """Use the old destination twice, including after a partial update."""
    for name, _, _ in word_types():
        yield f"""
func mix_{name}(a, b, c {name}, limit int64) {name} {{
	for i in int64(0)..limit {{
		old := a
		a = a.wrap_mul(b).wrap_add(c)
		b = b.wrap_add(old) ^ c
		c = c.wrap_sub(a).wrap_add(old)
		if (i & 1) == 0 {{
			a = a.wrap_mul(a).wrap_sub(a)
		}} else {{
			b = (b >> 3).wrap_add(b)
		}}
		if c < a {{
			b = b.wrap_add(c).wrap_sub(a)
		}}
	}}
	return a ^ b ^ c
}}

func divide_{name}(a, b, quotient, remainder {name}) Result {{
	assert(checked(a / b)? == quotient)?
	assert(checked(a % b)? == remainder)?
	assert(checked(a / 7)? == a.try_div(7)?)?
	assert(checked(a % 8)? == a.try_mod(8)?)?
}}
"""


def arithmetic_checks():
    # Calculate the results with unbounded Python integers. A right shift
    # and a comparison observe the signedness of the preceding narrow writes.
    for name, width, signed in word_types():
        sign = (1 << (width - 1)) if signed else 0
        mask = (1 << width) - 1

        def narrow(x):
            return ((x + sign) & mask) - sign

        for limit in (0, 1, 2, 6, 31, 257):
            inputs = (narrow(-7 - limit), narrow(1 << (width - 1)), narrow(0xa3c74dd5))
            a, b, c = inputs
            for i in range(limit):
                old = a
                a = narrow(a * b + c)
                b = narrow((b + old) ^ c)
                c = narrow(c - a + old)
                if i % 2 == 0:
                    a = narrow(a * a - a)
                else:
                    b = narrow((b >> 3) + b)
                if c < a:
                    b = narrow(b + c - a)
            arguments = ", ".join(str(x) for x in inputs)
            yield f"\tassert(mix_{name}({arguments}, {limit}) == {a ^ b ^ c})?\n"

        # ATL truncates towards zero. Python's // rounds towards -infinity.
        for a, b in ((-1, 7), (mask >> 1, -3), (1 << (width - 1), -8),
                     (0x9b7cb043f95134d7, 0x8ac2fb05), (17, -1)):
            a, b = narrow(a), narrow(b)
            quotient = abs(a) // abs(b)
            if (a < 0) != (b < 0):
                quotient = -quotient
            yield f"\tdivide_{name}({a}, {b}, {quotient}, {a - quotient * b})?\n"
            if not signed:
                m = mask - 10
                yield f"\tassert({name}({a}).try_mul_mod({b}, {m})? == {(a * b) % m})?\n"


def joins(count):
    # Late predecessors and loop back edges can disprove an early constant.
    yield """
func select_path(seed int64, limit int64) int64 {
	var initial int64
	for {
"""
    for i in range(count):
        yield f"""		if seed == {i} {{
			initial = 40
			break
		}}
"""
    yield """		initial = 9
		break
	}
	value := initial
	for i in int64(0)..limit {
		if value == 40 {
			value = 7
			continue
		}
		if (i & 1) == 0 {
			value = value.wrap_mul(3)
		} else {
			value = value.wrap_sub(2)
		}
	}
	return value
}
"""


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

"""
    yield from arithmetic()
    yield from joins(count)
    yield """
func exercise() Result {
	pump()
	assert(ticks == 7)?
	assert(select_path(0, 0) == 40)?
	assert(select_path(-1, 0) == 9)?
	assert(select_path(99, 4) == 13)?
	assert(select_path(-1, 4) == 73)?
"""
    yield from arithmetic_checks()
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


def check_dominators(section):
    # An independent, deliberately simple fixed point over sets of blocks.
    # Every strict dominator must be the parent or one of its ancestors.
    parents = {}
    sources = {}
    for block, parent, outgoing in re.findall(r"\bb(\d+) idom b(\d+) ->(.*)", section):
        parents[int(block)] = int(parent)
        for target in re.findall(r"=b(\d+)", outgoing):
            sources.setdefault(int(target), set()).add(int(block))
    if parents.get(0) != 0 or set(sources) != parents.keys() - {0}:
        raise AssertionError("the listed CFG must have one entry")
    all_blocks = sum(1 << block for block in parents)
    dom = dict.fromkeys(parents, all_blocks)
    dom[0] = 1
    changed = True
    while changed:
        changed = False
        for block, incoming in sources.items():
            common = all_blocks
            for source in incoming:
                common &= dom[source]
            current = common | (1 << block)
            if current != dom[block]:
                dom[block] = current
                changed = True
    for block, parent in parents.items():
        if block and dom[parent] != dom[block] ^ (1 << block):
            raise AssertionError(f"b{parent} is not the immediate dominator of b{block}")


def check_joins(listing):
    # Match phi arguments to CFG edges, including duplicate destinations.
    carried_memory = False
    for section in listing.split("func ")[1:]:
        check_dominators(section)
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


def check_memory(compiler, listing):
    """Compare the same graph before and after eliminating redundant accesses."""
    directory = Path(__file__).resolve().parents[1] / "language" / "optimization"

    def inspect(level, filename="memory_test.atl"):
        source = directory / filename
        run([compiler, "ssa", "-test", level, "-verify-ir", "-o", listing, source])
        graphs = {}
        for section in listing.read_text(encoding="utf-8").split("func ")[1:]:
            name, *lines = section.splitlines()
            rows = []
            for line in lines:
                if " = " in line:
                    identifier, value = line.split(" = ", 1)
                    rows.append((identifier.split()[1], value.split()))
            graphs[re.sub(r"^atl_\d+_", "", name)] = rows
        return graphs

    original = inspect("-O0")
    optimized = inspect("-O3")

    def live(graphs, function, kind):
        return [row for _, row in graphs[function] if row[0] == kind and "dead" not in row]

    for kind in ("bounds", "element"):
        before = live(original, "pair_at", kind)
        after = live(optimized, "pair_at", kind)
        if len(before) != 2 * len(after) or len(after) != 2:
            raise AssertionError(f"expected one {kind} per distinct slice")
    if len(live(optimized, "invalidated", "bounds")) != 2:
        raise AssertionError("a resized collection or changed index needs another check")

    def indirect(graphs, function):
        return [row for row in live(graphs, function, "load") if any(x.startswith("*s") for x in row)]

    for function in ("independent_fields", "changed_field", "expanded_fields", "expanded_change"):
        if len(indirect(optimized, function)) != 1:
            raise AssertionError(f"{function} should read the incoming field just once")
    if len(indirect(optimized, "conditional_update")) != 2:
        raise AssertionError("a conditional whole-object write must invalidate the field")
    for function in ("read_after_disjoint_store", "read_after_join", "nested_fields"):
        if not indirect(original, function) or indirect(optimized, function):
            raise AssertionError(f"failed to forward the known store in {function}")
    for function in ("read_after_replacement", "read_across_loop"):
        if not indirect(optimized, function):
            raise AssertionError(f"forwarded through a possible clobber in {function}")

    def removed_writes(function):
        return sum(row[0] == "assign" and "dead" in row and any(x.startswith("*s") for x in row)
                   for _, row in optimized[function])

    if removed_writes("overwrite") != 1 or removed_writes("replace_on_both_paths") != 1:
        raise AssertionError("a guaranteed overwrite left a redundant store")
    if removed_writes("loop_with_final_store") != 2:
        raise AssertionError("a loop with a guaranteed final overwrite retained a dead store")
    if removed_writes("observe_on_one_path") or removed_writes("replace_after_loop"):
        raise AssertionError("a conditional observation or zero-trip exit lost a store")
    calls = {value for value, row in optimized["overwrite"] if row[0] == "direct"}
    inputs = {x.split("=")[1] for row in live(optimized, "overwrite", "load")
              for x in row if x.startswith("memory=")}
    if len(calls & inputs) != 1:
        raise AssertionError("only the mutating call should supply a new memory version")

    def aggregate_accesses(level):
        graphs = inspect(level, "records_test.atl")
        return [row for kind in ("load", "assign") for row in live(graphs, "move_x", kind)
                if "u192" in row or any(x.startswith("memory=") for x in row)]

    if not aggregate_accesses("-O0") or aggregate_accesses("-O3"):
        raise AssertionError("direct copies of three independent fields should promote together")


def check_profile(compiler, directory, binary, source, listing):
    """The same site is hit by both workers. Only one call to adjust is hot."""
    profile = directory / "training run.atlp"
    source.write_text("""// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import std.thread
import std.os.arguments as os

func adjust(x int64) int64 {
	v := x.wrap_mul(5)
	if x < 5 {
		return v.wrap_add(17)
	}
	return v.wrap_sub(1)
}

func sample(limit int64) Result<int64> {
	var total int64
	for i in int64(0)..limit {
		if i < 4094 {
			total = total.wrap_add(adjust(i))
		} else {
			total = total.wrap_add(1)
		}
	}
	return total
}

func exercise() Result {
	pending first := thread.start(sample, int64(4096))?
	pending next := thread.start(sample, int64(4096))?
	assert(thread.join(move(first))? == 41887853)?
	assert(thread.join(move(next))? == 41887853)?
	// This call remains cold despite sharing a callee with both workers.
	assert(adjust(4) == 37)?
}

func main() int32 {
	if exercise() is Result.Err(err) {
		return 1
	}
	if os.arg_count() > 0 {
		return 12
	}
	return 0
}
""", encoding="utf-8", newline="\n")
    generate = [compiler, "build", "-verify-ir", "-O1", "-profile-generate", profile]
    run([*generate, "-o", binary, source])
    expect_status([binary, "return-nonzero"], 12)
    data = profile.read_bytes()
    if not data.startswith(b"ATLPGO01"):
        raise AssertionError("missing profile header on nonzero return")
    hits = [value for (value,) in struct.iter_unpack("<Q", data[40:])]
    if hits.count(4094 * 2) < 2 or 4089 * 2 not in hits or 5 * 2 + 1 not in hits:
        raise AssertionError("lost counts across worker and main thread calls")

    def calls(*options):
        run([compiler, "ssa", "-O3", *options, "-o", listing, source])
        text = listing.read_text(encoding="utf-8")
        result = {}
        for section in text.split("func ")[1:]:
            name = re.sub(r"^atl_\d+_", "", section.splitlines()[0])
            result[name] = section.count(" = direct ")
        return result

    use = ["-profile-use", profile]
    before = calls()
    after = calls(*use)
    if before["sample"] != after["sample"] + 1 or before["exercise"] != after["exercise"]:
        raise AssertionError("profile did not distinguish the hot and cold callers")
    build = [compiler, "build", "-O3", "-verify-ir", *use, "-o", binary, source]
    run(build)
    run([binary])
    # Replacing the file at the same path must invalidate the cached build.
    profile.write_bytes(data[:-1])
    expect_status(build, 1)
    profile.write_bytes(data)
    expect_status([compiler, "obj", "-O3", *use, "-D", "DIFFERENT", "-o", directory / "bad.o", source], 1)
    source.write_text(source.read_text(encoding="utf-8").replace("4094", "4093"), encoding="utf-8", newline="\n")
    expect_status(build, 1)


def verify(compiler, work):
    directory = work / "optimizer"
    directory.mkdir(exist_ok=True)
    source = directory / "program.atl"
    source.write_text("".join(fixture(131)), encoding="utf-8", newline="\n")
    listing = directory / "program.ssa"
    check_memory(compiler, listing)
    original = directory / "original.o"
    verified = directory / "verified.o"
    binary = directory / ("app.exe" if sys.platform == "win32" else "app")
    visitors = Path(__file__).resolve().parents[1] / "attributes" / "sharing_test.atl"
    for mode in ("-release", "-debug"):
        run([compiler, "ssa", mode, "-O0", "-o", listing, source])
        check_joins(listing.read_text(encoding="utf-8"))
        for level in ("-O0", "-O1", "-O2", "-O3", "-Os"):
            args = [compiler, "obj", mode, level]
            # The inline budget changes whether the visitor body has already
            # been lowered when the next generic wrapper binds its callback.
            run([*args, "-test", "-verify-ir", "-o", verified, visitors])
            run([*args, "-o", original, source])
            run([*args, "-verify-ir", "-o", verified, source])
            if not filecmp.cmp(original, verified, shallow=False):
                raise AssertionError(f"{mode} {level} verification changed the object")
            run([compiler, "link", verified, compiler.parent / "runtime.o", binary])
            run([binary])
    check_profile(compiler, directory, binary, source, listing)
    print("Verified profile-guided inlining, SSA joins, verifier neutrality and execution at all optimization levels")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

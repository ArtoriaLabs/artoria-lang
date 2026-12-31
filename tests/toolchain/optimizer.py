# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Cross-check optimization levels, SSA structure and verifier neutrality."""
from collections import Counter
import filecmp
from pathlib import Path
import re
import struct
import sys

from native import expect_status, run
from vector_expressions import generate as vector_expressions

FIELD_COUNT = 73


def word_types():
    for width in (8, 16, 32, 64):
        for signed in (False, True):
            yield f"{'int' if signed else 'uint'}{width}", width, signed


def arithmetic():
    """Use the old destination twice, including after a partial update."""
    for name, _, _ in word_types():
        yield f"""
@pure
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

@pure
func step_{name}(x, i, end {name}) {name} {{
	for i < end {{
		x = x.wrap_mul(6).wrap_add(i.wrap_mul(11)).wrap_sub(7)
		i = i.wrap_add(3)
	}}
	return x
}}

@pure
func fixed_{name}(x {name}) {name} {{
	for i in {name}(2)..99 {{
		x = i.wrap_sub(x.wrap_mul(31)).wrap_add(17)
	}}
	return x
}}

@pure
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

        # Large and even multipliers, narrow truncation, short prefixes
        # and both ends of the representable range. Use a scalar oracle.
        minimum = -sign
        maximum = mask - sign
        for span in (0, 1, 6, 9, 12, 69):
            start = (minimum if span % 2 else maximum - span)
            seed = narrow(0x9e3779b97f4a7c15 - span)
            expected = seed
            end = start + span
            for i in range(start, end, 3):
                expected = narrow(expected * 6 + i * 11 - 7)
            yield f"\tassert(step_{name}({seed}, {start}, {end}) == {expected})?\n"
        expected = minimum
        for i in range(2, 99):
            expected = narrow(i - expected * 31 + 17)
        yield f"\tassert(fixed_{name}({minimum}) == {expected})?\n"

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
@pure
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


def wide_records():
    # Read a whole set of fields before updating more than a word of
    # independently tracked regions. Vary order and control flow.
    fields = range(FIELD_COUNT)
    yield "\nstruct Packet {\n"
    for i in fields:
        yield f"\tvar v{i} int64\n"
    yield """}

@no_heap
func transmit(@borrow_mut previous, current Packet, seed int64, reverse bool) int64 {
	var total int64
"""
    for i in fields:
        yield f"\ttotal = total.wrap_add(previous.v{i})\n"
    for i in reversed(fields):
        yield f"\tcurrent.v{i} = seed\n"
    yield "\tif reverse {\n"
    for i in fields:
        yield f"\t\tcurrent.v{i} = seed.wrap_sub({i + 1})\n"
    yield "\t} else {\n"
    for i in fields:
        yield f"\t\tcurrent.v{i} = seed.wrap_add({i + 1})\n"
    yield """	}
	return total
}

@pure
func wide_local(seed int64) int64 {
	var row Packet
	var total int64
"""
    for i in fields:
        yield f"\trow.v{i} = seed.wrap_mul({i + 1})\n"
    for i in reversed(fields):
        yield f"\ttotal = total.wrap_add(row.v{i})\n"
    yield """	return total
}
"""


def fixture(count):
    yield """// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

from std.errors import CommonError

var ticks int64

@no_heap
func running() bool => ticks < 7

@no_heap
func advance() {
	ticks = ticks.wrap_add(1)
}

@no_heap
func pump() {
	for running() {
		advance()
	}
}

struct Pair {
	var x, y int64
}

@pure
func read(n int64) Result<int64> {
	if n == 0 {
		return_err CommonError.NotFound
	}
	return n.wrap_mul(31)
}

@pure
func decode(seed int64) Result<int64> {
	var total Pair
"""
    for i in range(count):
        yield f"\tv{i} := read(seed.wrap_add({i}))?\n"
    yield "\tif seed > 2 {\n"
    for i in range(0, count, 3):
        yield f"\t\tv{i} = v{i}.wrap_mul(5)\n"
    yield "\t}\n"
    # Unlike the shared branch, these have independent dominance
    # frontiers. A second update reaches the final read through a loop.
    for i in range(count):
        yield f"""	if seed != {i} {{
		v{i} = v{i}.wrap_add({i})
	}}
"""
    yield "\tfor j in int64(0)..3 {\n"
    for i in range(0, count, 7):
        yield f"""		if j == (v{i} & 3) {{
			v{i} = v{i}.wrap_add(seed)
		}}
"""
    yield "\t}\n"
    for i in range(count):
        key = "x" if i % 2 == 0 else "y"
        yield f"\ttotal.{key} = total.{key}.wrap_add(v{i})\n"
    yield """	return total.x.wrap_mul(7).wrap_sub(total.y)
}

"""
    yield from arithmetic()
    yield from joins(count)
    yield from wide_records()
    yield """
@no_heap
func exercise() Result {
	pump()
	assert(ticks == 7)?
	assert(select_path(0, 0) == 40)?
	assert(select_path(-1, 0) == 9)?
	assert(select_path(99, 4) == 13)?
	assert(select_path(-1, 4) == 73)?
"""
    yield from arithmetic_checks()
    total = sum(range(1, FIELD_COUNT + 1))
    yield f"""	var first, second Packet
	assert(transmit(first, second, 6, false) == 0)?
	assert(transmit(second, first, 10, true) == {6 * FIELD_COUNT + total})?
	assert(transmit(first, second, 3, false) == {10 * FIELD_COUNT - total})?
	assert(wide_local(17) == {17 * total})?
"""
    for seed in (1, 2, 3, 99):
        fields = [(seed + i) * 31 * (5 if seed > 2 and i % 3 == 0 else 1)
                  + (i if seed != i else 0) for i in range(count)]
        for j in range(3):
            for i in range(0, count, 7):
                if j == fields[i] & 3:
                    fields[i] += seed
        expected = sum(fields[::2]) * 7 - sum(fields[1::2])
        yield f"\tassert(decode({seed})? == {expected})?\n"
    yield f"""	if decode(-{count // 2}) is Result.Err(error) {{
		assert(error is CommonError.NotFound)?
		return
	}}
	assert(false)?
}}

@no_heap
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
    return dom


def check_pump_memory(section, dom, sources, header, phi, incoming):
    # running() must see the prior iteration's advance(), or the initial
    # memory on entry. A join anywhere else says nothing about this loop.
    values = {value: (int(block), data) for block, value, data in
              re.findall(r"\bb(\d+) v(\d+) = (.*)", section)}
    edges = {bool(dom[sources[edge]] & (1 << header)): value for edge, value in incoming}
    if len(incoming) != 2 or len(edges) != 2:
        raise AssertionError("pump needs one entering edge and one loop back edge")
    if values[edges[False]] != (0, "entry memory.all"):
        raise AssertionError("the initial pump iteration must use the incoming memory")
    calls = {value: re.search(r"\bmemory=v(\d+)", data)[1]
             for value, (_, data) in values.items() if data.startswith("direct ")}
    last = edges[True]
    if len(calls) != 2 or calls.get(calls.get(last)) != phi or values[calls[last]][0] != header:
        raise AssertionError("expected pump memory cycle through running and advance")


def check_joins(listing):
    # Match phi arguments to CFG edges, including duplicate destinations.
    carried_memory = False
    for section in listing.split("func ")[1:]:
        name = section.splitlines()[0]
        dom = check_dominators(section)
        incoming = {}
        sources = {}
        for block, outgoing in re.findall(r"\bb(\d+) idom b\d+ ->(.*)", section):
            for edge, target in re.findall(r"\bedge(\d+)=b(\d+)", outgoing):
                incoming.setdefault(target, set()).add(edge)
                sources[edge] = int(block)
        if "0" in incoming:
            raise AssertionError("function entry has predecessors")
        for block, phi, kind, inputs in re.findall(r"\bb(\d+) v(\d+) = phi (\S+)(.*)", section):
            supplied = re.findall(r"\bedge(\d+)=v(\d+)", inputs)
            if sorted(edge for edge, _ in supplied) != sorted(incoming[block]):
                raise AssertionError(f"wrong predecessor set for b{block} {kind}")
            if name.endswith("_pump") and kind == "memory.all":
                check_pump_memory(section, dom, sources, int(block), phi, supplied)
                carried_memory = True
    if not carried_memory:
        raise AssertionError("missing memory join across pump's loop")


def inspect(compiler, listing, filename, level="-O3", stage=None, target=None, remarks=None):
    source = Path(__file__).resolve().parents[1] / "language" / "optimization" / filename
    args = [compiler, "ssa", "-test", level, "-verify-ir", "-o", listing]
    if stage:
        args.extend(("-stage", stage))
    if target:
        args.extend(("-target", target))
    if remarks is None:
        run([*args, source])
    else:
        result = run([*args, "-opt-report", source], capture=True)
        for line in (result.stdout + result.stderr).decode("utf-8").splitlines():
            if line.startswith("opt "):
                function = line.split(maxsplit=2)[1]
                remarks[function] = Counter({
                    key: int(value) for key, value in re.findall(r" ([a-z-]+)=(\d+)", line)
                })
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


def live(graphs, function, kind):
    return [row for _, row in graphs[function] if row[0] == kind and "dead" not in row]


def unsigned_checks(graphs, function, op=">="):
    """Ordinary slice methods compare a usize position with a length."""
    conditions = {token[10:] for row in live(graphs, function, "branch")
                  for token in row if token.startswith("condition=")}
    return [row for value, row in graphs[function]
            if value in conditions and row[:3] == ["predicate", op, "u64"]]


def check_switch_values(compiler, listing):
    graphs = inspect(compiler, listing, "switch_values_test.atl")
    if live(graphs, "uniform", "branch") or live(graphs, "uniform", "address"):
        raise AssertionError("identical arms still dispatch on the key")
    if live(graphs, "descending", "address") or len(live(graphs, "descending", "compare")) > 1:
        raise AssertionError("linear results still require a table or a search")

    if not live(graphs, "channel_name", "jump_table"):
        raise AssertionError("dense string results should select an arm directly")
    if len(live(graphs, "route", "direct")) > 2:
        raise AssertionError("grouped cases must not duplicate their call site")

    for name, expected in (("channel", None), ("indexed", "zero_extend"), ("chained", "phi")):
        # The key comparison probes a candidate row. A direct lookup gets
        # its row from the index, a chain joins the head and the next link.
        definitions = dict(graphs[name])
        rows = [definitions[arg.removeprefix("index=")][0]
                for comparison in live(graphs, name, "compare")
                for arg in comparison if arg.startswith("index=")]
        if rows != ([] if expected is None else [expected]):
            raise AssertionError(f"Unexpected sparse lookup in {name}: {rows}")


def check_arguments(compiler, listing):
    initial = inspect(compiler, listing, "calls_test.atl", stage="initial")

    def fixed(function):
        return {row[1]: token for row in live(initial, function, "entry")
                for token in row if token.startswith("known(")}

    if fixed("interpret") != {"arg1": "known(1)", "arg2": "known(7)"}:
        raise AssertionError("lost a fixed mode or iteration count across direct calls")
    if fixed("downstream") != {"arg1": "known(1)", "arg2": "known(4)"}:
        raise AssertionError("lost constant arguments passed through a second function")
    if fixed("even_turn") or fixed("odd_turn"):
        raise AssertionError("a recursive cycle can change its own inputs")
    if fixed("adjust") != {"arg2": "known(4)"} or fixed("adjust_const") != {
            "arg1": "known(1)", "arg2": "known(4)"}:
        raise AssertionError("a function variant must preserve the original's fixed arguments")
    caller = "callback_keeps_its_full_contract"
    if not live(initial, caller, "direct") or not live(initial, caller, "dispatch") or fixed("calculate"):
        raise AssertionError("direct calls cannot constrain the inputs of an escaped function")

    final = inspect(compiler, listing, "calls_test.atl")
    if live(final, "interpret", "branch") or live(final, "adjust_const", "branch"):
        raise AssertionError("the fixed mode and trip count should eliminate control flow")
    if not live(final, "adjust", "branch"):
        raise AssertionError("lost the fallback for a runtime mode")
    if live(final, "downstream", "branch") or live(final, "downstream", "phi"):
        raise AssertionError("a constant inside a loop should enable recurrence simplification")
    if any(name.endswith("_const") for name in inspect(compiler, listing, "calls_test.atl", "-O2")):
        raise AssertionError("unexpected function duplication below -O3")


def check_packing(compiler, listing):
    for target in ("linux-amd64", "linux-arm64"):
        graphs = inspect(compiler, listing, "loops_test.atl", stage="loops", target=target)
        if not any("rescheduled" in row for _, row in graphs["adjust"]):
            raise AssertionError(f"{target} should still pack independent updates")
        for name in ("adjust_head", "adjust_and_read", "adjust_and_replace", "observe_adjustments"):
            moved = {v for v, row in graphs[name] if "rescheduled" in row}
            # Reconstructing SSA can turn a forwarded load into an ordinary
            # second use of the same definition.
            updates = {v for v, row in graphs[name] if row[:2] == ["binary", "wrap_add"] and "dead" not in row}
            loads = live(graphs, name, "load")
            uses = {m[1] for row in loads for token in row if (m := re.fullmatch(r"reuse\((v\d+)\)", token))}
            operands = Counter(token[8:] for row in loads for token in row if token.startswith("operand="))
            uses.update(v for v in updates if operands[v] > 1)
            # An overwritten store may disappear altogether. In that
            # case the scalar result must still reach the return.
            returned = {item[8:] for row in live(graphs, name, "ret")
                        for item in row if item.startswith("operand=")}
            uses.update(item[8:] for value, row in graphs[name]
                        if value in returned and row[0] == "load"
                        for item in row if item.startswith("operand="))
            uses.intersection_update(updates)
            if not uses or moved.intersection(uses):
                raise AssertionError(f"{target} lost a forwarded value in {name}")

        # The default dump must describe the published vector program.
        final = inspect(compiler, listing, "loops_test.atl", target=target)
        for name, op in (("adjust", "vector_add"), ("combine", "vector_xor"), ("combine", "vector_sub")):
            if len(live(final, name, op)) != 1:
                raise AssertionError(f"{target} final {name} missing the packed {op}")
            if any("rescheduled" in row or "dead" in row for _, row in final[name]):
                raise AssertionError(f"unapplied edits in {target} final {name}")


def check_expressions(compiler, listing):
    source = listing.with_name("expressions.atl")
    source.write_text("".join(vector_expressions()), encoding="utf-8", newline="\n")
    for target in ("linux-amd64", "linux-arm64"):
        graphs = inspect(compiler, listing, "expressions_test.atl", target=target)
        for name in ("pressure_collision", "pressure_sum"):
            if not live(graphs, name, "vector_add"):
                raise AssertionError(f"{target} fell back to scalar code for {name}")
        graphs = inspect(compiler, listing, source, target=target)
        maps = [rows for key, rows in graphs.items() if key.startswith("map_")]
        packed = sum(any(row[0].startswith("vector_") for _, row in rows) for rows in maps)
        if not maps or packed * 3 < len(maps):
            raise AssertionError(f"{target} packed too few generated expressions ({packed}/{len(maps)})")
    for level in ("-O0", "-O3"):
        run([compiler, "test", "-force", level, "-verify-ir", source])


def check_vector_shapes(compiler, listing):
    cases = {
        "shift_pixels": ("vector_add", "u8x16"),
        "invert_pixels": ("vector_sub", "u8x16"),
        "mix_samples": ("vector_sub", "u16x8"),
        "advance_times": ("vector_add", "u64x2"),
        "cross_pairs": ("vector_xor", "u128"),
        "rotate_words": ("vector_xor", "u128"),
        "scale_wave": ("vector_fmul", "f32x4"),
        "divide_wave": ("vector_fdiv", "f64x2"),
        "translate_wave": ("vector_fadd", "f64x2"),
        "subtract_both": ("vector_sub", "u64x2"),
        "product_pixels": ("vector_mul", "u8x16"),
        "product_samples": ("vector_mul", "u16x8"),
        "product_words": ("vector_mul", "u32x4"),
        "product_mix": ("vector_mul", "u32x4"),
        "product_pressure": ("vector_mul", "u32x4"),
        "step_axes": ("vector_fadd", "f32x4"),
        "pair_values": ("vector_fsub", "f64x2"),
        "move_coordinate": ("vector_fadd", "f32x4"),
        "interpolate_coordinate": ("vector_fsub", "f32x4"),
        "blend_arrays": ("vector_fmul", "f32x4"),
        "advance_positions": ("vector_fadd", "f64x2"),
        "subtract_from": ("vector_sub", "u16x8"),
        "difference": ("vector_sub", "u32x4"),
    }
    for target in ("linux-amd64", "linux-arm64"):
        final = inspect(compiler, listing, "vector_test.atl", target=target)
        for name, (operation, shape) in cases.items():
            if not any(shape in row for row in live(final, name, operation)):
                raise AssertionError(f"{target} failed to pack {name} as {operation} {shape}")
        for name in ("subtract_and_read", "prefix_sum", "overwrite_from_neighbor",
                     "stagger_coordinate", "chain_values"):
            if any(row[0].startswith("vector_") for _, row in final[name]):
                raise AssertionError(f"unsafe packing of a dependent operation in {name}")

        # Sampling x and y keeps their definitions live. The independent
        # suffix (z,w) can still become a low-half pair.
        sampled = "update_and_sample"
        if not live(final, sampled, "binary") or len(live(final, sampled, "vector_fadd")) != 1:
            raise AssertionError(f"{target} failed to preserve the sample while packing the suffix")

        remarks = {}
        groups = inspect(compiler, listing, "components_test.atl", target=target, remarks=remarks)
        for name, op in (("normalize_uv", "vector_fdiv"), ("adjust_channels", "vector_add"),
                         ("translate_vertex", "vector_fadd")):
            if remarks[name]["narrow-packs"] != 1 or not live(groups, name, op):
                raise AssertionError(f"{target} missed the compact group in {name}")
            for kind in ("load", "assign"):
                for row in live(groups, name, kind):
                    if any(token.startswith("*s") for token in row) and "u128" in row:
                        raise AssertionError(f"{target} widened a partial {kind} in {name}")
        if len(live(groups, "adjust_rotation", "vector_fsub")) != 1 or remarks["adjust_rotation"]["narrow-packs"]:
            raise AssertionError(f"{target} missed the full permutation")
        if len(live(groups, "combine_axes", "vector_fsub")) != 6:
            raise AssertionError(f"{target} misestimated register demand for a right-nested expression")
        squares = live(groups, "square_axes", "vector_fmul")
        if len(squares) != 1 or len(live(groups, "square_axes", "load")) != 1:
            raise AssertionError(f"{target} reloaded a repeated field group")
        for name in ("advance_pair", "double_three"):
            if remarks[name]["packs-after-unroll"] != 1 or not live(groups, name, "vector_fadd"):
                raise AssertionError(f"{target} did not revisit the small unrolled array in {name}")
            if live(groups, name, "element"):
                raise AssertionError(f"{target} kept a fully specialized address in {name}")
        if not live(groups, "increment_words", "vector_add"):
            raise AssertionError(f"{target} missed a small integer array")
        for name in ("skip_component", "different_order", "cascade"):
            if any(row[0].startswith("vector_") for _, row in groups[name]):
                raise AssertionError(f"{target} changed the field mapping in {name}")

        remarks = {}
        slices = inspect(compiler, listing, "slices_test.atl", target=target, remarks=remarks)
        for name, operation in (("middle", "vector_add"), ("narrow_range", "vector_mul"),
                                ("nested_ranges", "vector_xor"), ("nested_ranges", "vector_add"),
                                ("map_slice", "vector_add"), ("offset_slice", "vector_sub"),
                                ("intersect", "vector_and")):
            if not live(slices, name, operation):
                raise AssertionError(f"{target} failed to vectorize {name} with {operation}")
        # Do not compare two read-only streams for overlap or re-check
        # a length that supplied the loop's own exclusive upper bound.
        for name, lengths, aliases in (("map_slice", 2, 2), ("offset_slice", 1, 1), ("intersect", 1, 0)):
            report = remarks[name]
            if (report["length-checks"], report["alias-checks"]) != (lengths, aliases):
                raise AssertionError(f"{target} incorrect guards for {name} in {report}")
            if len(unsigned_checks(slices, name)) != lengths:
                raise AssertionError(f"{target} lost the scalar failure path in {name}")

        # A reduction may count a narrower input, but it must widen the
        # masks before accumulation. Check both the packed and scalar cases.
        branches = inspect(compiler, listing, "predication_test.atl", target=target, remarks=remarks)
        unsigned = "vector_above" if target == "linux-arm64" else "vector_greater"
        for name, op in (("count_above", unsigned), ("count_at_most", unsigned),
                         ("positive_total", "vector_greater"), ("bounce", "vector_flt"),
                         ("clip", "vector_fle")):
            if not live(branches, name, op):
                raise AssertionError(f"{target} kept a scalar condition in {name}")
        if not any("u64x2" in row for row in live(branches, "count_at_most", "vector_sub")):
            raise AssertionError(f"{target} narrowed the counter to the width of the input")
        for name in ("byte_matches", "word_at_least", "byte_below", "count_byte"):
            if not live(branches, name, "vector_byte_sums") or not any(
                    "u64x2" in row for row in live(branches, name, "vector_add")):
                raise AssertionError(f"{target} failed to widen narrow comparisons in {name}")
        if remarks["bounce"]["alias-checks"] != 1:
            raise AssertionError(f"{target} missed the overlap check between two writable slices")
        for name in ("update_prefix", "first_large", "checked_count"):
            if any(row[0].startswith("vector_") for _, row in branches[name]):
                raise AssertionError(f"{target} speculated a guarded access or early exit in {name}")

        # Projection through a row and two named column loans carry the
        # same disjointness proof. Unrelated descriptors need a guard.
        source = Path(__file__).resolve().parents[1] / "collections" / "soa_test.atl"
        columns = inspect(compiler, listing, source, target=target, remarks=remarks)
        if live(columns, "gather_bits", "bit_cast"):
            raise AssertionError(f"{target} loaded a column into the wrong register class")
        for name, guards in (("advance", 0), ("advance_columns", 0), ("advance_pair", 1)):
            if not live(columns, name, "vector_fadd") or remarks[name]["alias-checks"] != guards:
                raise AssertionError(f"{target} incorrect column vectorization for {name} in {remarks[name]}")

        shifts = inspect(compiler, listing, "shifts_test.atl", target=target, remarks=remarks)
        for name, shape in (("top_bits", "u8x16"), ("mix_bits", "u32x4"), ("wide_bits", "u64x2")):
            if not any(shape in row for row in live(shifts, name, "shift_vector")):
                raise AssertionError(f"{target} missing {shape} logical shift in {name}")
        if not any("u16x8" in row for row in live(shifts, "rotate_halfwords", "rotate_vector_right")):
            raise AssertionError(f"{target} did not combine complementary shifts into a packed rotation")
        rotations = live(shifts, "rotate_elements", "rotate_vector_right")
        for shape in ("u16x8", "u32x4", "u64x2"):
            if not any(shape in row for row in rotations):
                raise AssertionError(f"{target} did not vectorize {shape} rotations")
        if live(shifts, "signs", "shift_vector"):
            raise AssertionError(f"{target} replaced an arithmetic shift with a logical shift")
        # Two 32-bit packed products cost 12 instructions on baseline
        # AMD64 and two on ARM64. Four elements need a different choice.
        if target == "linux-amd64":
            counts = remarks["triple_product"]
            if live(shifts, "triple_product", "vector_mul") or counts["miss-cost"] != 1 or counts["pack-miss-cost"] != 1:
                raise AssertionError("loop and statement packing should each decline the expensive SSE2 product")
        elif len(live(shifts, "triple_product", "vector_mul")) != 2:
            raise AssertionError("missed a short profitable NEON product")

        reductions = inspect(compiler, listing, "reduction_test.atl", target=target)
        for name, shape in (("sum_bytes", "u8x16"), ("sum_samples", "u16x8"),
                            ("sum_words", "u32x4"), ("full_sum", "u64x2")):
            if len(live(reductions, name, "vector_sum")) != 1 or not any(
                    shape in row for row in live(reductions, name, "vector_add")):
                raise AssertionError(f"missing modular {shape} reduction in {name}")
        for name in ("dot", "dot_wide"):
            if not live(reductions, name, "vector_fmul") or not live(reductions, name, "fadd"):
                raise AssertionError(f"expected packed products followed by ordered additions in {name}")
            if live(reductions, name, "vector_fadd"):
                raise AssertionError(f"{name} reassociated floating-point additions")
        if live(reductions, "chain", "vector_add"):
            raise AssertionError("regrouped a non-associative recurrence")


def check_deletion(compiler, listing):
    for level in ("-O1", "-O3"):
        remarks = {}
        graphs = inspect(compiler, listing, "deletion_test.atl", level, remarks=remarks)
        for function, count in (("sequential", 2), ("odd_stride", 1)):
            if remarks[function]["deleted-loops"] != count or live(graphs, function, "branch"):
                raise AssertionError(f"{level} did not remove the finite loops in {function}")
        for function in ("changes_limit", "record_step"):
            if not live(graphs, function, "branch"):
                raise AssertionError(f"{level} lost observable changes in {function}")
        # Other levels can specialize the entry arguments. At -O1 an
        # arbitrary start may never reach a stop of different parity.
        if level == "-O1" and not live(graphs, "stays_in_residue_class", "branch"):
            raise AssertionError("even stride with an unknown residue was assumed to terminate")


def check_induction(compiler, listing):
    initial = inspect(compiler, listing, "induction_test.atl", stage="initial")
    final = inspect(compiler, listing, "induction_test.atl")
    remarks = {}
    inspect(compiler, listing, "induction_test.atl", level="-O2", remarks=remarks)
    if not remarks["fill_prefix"]["unrolled"] or remarks["wrap_before_exit"]["unrolled"]:
        raise AssertionError("early exits require a non-wrapping upper bound")
    for name in ("descending", "ascending", "decreasing", "inclusive", "minimum_step", "fixed_partial", "add_bias"):
        if not live(initial, name, "phi") or live(final, name, "phi"):
            raise AssertionError(f"failed to specialize all iterations of {name}")
    for name in ("cross_high", "cross_low", "cross_signed", "live_counter", "multiply_bias", "windowed"):
        if not live(final, name, "phi"):
            raise AssertionError(f"lost a wrapping or observable loop counter in {name}")
    if len(live(final, "guarded", "phi")) >= len(live(initial, "guarded", "phi")):
        raise AssertionError("guarded loop did not specialize on its incoming edge")
    for name in ("decimate", "count_back", "mixed_bits", "descend_from", "endpoints", "reverse_range", "coupled"):
        def products(graphs):
            return sum(row[1] == "wrap_mul" for row in live(graphs, name, "binary"))

        if not live(final, name, "phi") or products(final) <= products(initial):
            raise AssertionError(f"missing partially unrolled loop in {name}")


def check_algebra(compiler, listing):
    initial = inspect(compiler, listing, "algebra_test.atl", stage="initial")
    final = inspect(compiler, listing, "algebra_test.atl")
    for name in ("with_bonus", "mirror", "changed_operand"):
        before = [row for row in live(initial, name, "binary") if row[1] == "wrap_mul"]
        after = [row for row in live(final, name, "binary") if row[1] == "wrap_mul"]
        if len(before) != 2 or len(after) != (2 if name == "changed_operand" else 1):
            raise AssertionError(f"incorrect product sharing across branches in {name}")
    for name in ("across_zero", "away_from_edges", "near_wrap"):
        if len(live(final, name, "predicate")) != 1 or live(final, name, "branch"):
            raise AssertionError(f"adjacent comparisons in {name} did not become one range test")
    for name in ("neutral", "cancel", "all_bits"):
        if not live(initial, name, "binary") or live(final, name, "binary"):
            raise AssertionError(f"{name} did not simplify to a value")
    if not any(row[1] == "^" for row in live(final, "compare_versions", "binary")):
        raise AssertionError("identified values across a mutation")
    effects = {v for v, row in final["keep_effect"] if row[0] in ("direct", "call", "assign")
               and any(part.startswith("memory=") for part in row)}
    if not any(f"memory={v}" in row for row in live(final, "keep_effect", "ret") for v in effects):
        raise AssertionError("folding an unused product removed a side effect")


def check_composition(compiler, listing):
    initial = inspect(compiler, listing, "loops_test.atl", stage="initial")
    final = inspect(compiler, listing, "loops_test.atl")

    def products(graphs, name):
        return sum(row[1] == "wrap_mul" for row in live(graphs, name, "binary"))

    for name in ("weighted", "unrolled_sum"):
        if not live(initial, name, "phi") or live(final, name, "phi"):
            raise AssertionError(f"expected full unrolling of {name}")
    # Replacing the sum by seed + 4*(x*y) + 6 adds a scale by a
    # literal. Only the product of the two variable inputs must be shared.
    constants = {v for v, row in final["weighted"] if row[0] == "literal"}
    dynamic = [row for row in live(final, "weighted", "binary") if row[1] == "wrap_mul"
               and not any(part.partition("=")[2] in constants for part in row)]
    if len(dynamic) != 1:
        raise AssertionError("unrolling duplicated an invariant product")
    if products(final, "unrolled_sum"):
        raise AssertionError("constant products survived unrolling")
    if products(initial, "folded_input") != 2 or products(final, "folded_input") != 1:
        raise AssertionError("a constant join should enable reuse of the first product")


def check_mutable_reuse(compiler, listing):
    initial = inspect(compiler, listing, "reuse_test.atl", stage="initial")
    final = inspect(compiler, listing, "reuse_test.atl")
    for name in ("retain_first", "across_path", "retain_multiple"):
        products = [sum(row[1] == "wrap_mul" for row in live(g, name, "binary"))
                    for g in (initial, final)]
        if products != [2, 1]:
            raise AssertionError(f"{name} failed to preserve the product across a reassignment")
    if not live(final, "across_path", "phi"):
        raise AssertionError("lost the conditional definition of the original variable")


def check_floating(compiler, listing):
    before = inspect(compiler, listing, "floating_test.atl", stage="initial")
    after = inspect(compiler, listing, "floating_test.atl")

    def count(graphs, name, op):
        return sum(row[1] == op for row in live(graphs, name, "binary"))

    for name, op in (("identical_products", "*"), ("repeated_quotient", "/")):
        if count(before, name, op) != 2 or count(after, name, op) != 1:
            raise AssertionError(f"identical floating-point operations survived in {name}")
    if count(after, "reversed_sum", "+") != 2:
        raise AssertionError("reordered floating-point operands")
    if count(after, "signed_zero", "+") != 1:
        raise AssertionError("folded a signed-zero-sensitive addition")
    for name, shape in (("read_payload", "u64"), ("decode_value", "f32")):
        reads = live(after, name, "load")
        if live(after, name, "bit_cast") or not any(shape in read for read in reads):
            raise AssertionError(f"expected a direct {shape} load in {name}")


def check_typed_joins(compiler, listing):
    before = inspect(compiler, listing, "joins_test.atl", stage="initial")
    after = inspect(compiler, listing, "joins_test.atl", stage="final")
    for name, integer in (("through_join", "i64"), ("combine_limits", "u32"), ("combine_signed", "i32")):
        if not any(row[1].startswith("local.") and integer in row for row in live(after, name, "phi")):
            raise AssertionError(f"{name} lost the {integer} join")
        if name == "through_join":
            products = [sum(row[1] == "wrap_mul" for row in live(g, name, "binary")) for g in (before, after)]
            if products != [2, 1]:
                raise AssertionError("the repeated product across a join should be computed once")
        elif not live(before, name, "guarded") or live(after, name, "guarded"):
            raise AssertionError(f"{name} failed to use the bounds from both predecessors")


def check_divisions(compiler, listing):
    before = inspect(compiler, listing, "division_test.atl", "-O2", "initial")
    after = inspect(compiler, listing, "division_test.atl", "-O2", "final")

    def divisions(graphs, name):
        return sorted(row[1] for row in live(graphs, name, "binary") if row[1] in ("/", "%"))

    for name in ("groups", "signed_digits"):
        if divisions(before, name) != ["%", "/"] or divisions(after, name) != ["/"]:
            raise AssertionError(f"{name} did not reuse the quotient")
    if divisions(after, "changed_dividend") != ["%", "/"]:
        raise AssertionError("combined divisions across a change to the dividend")


def check_memory(compiler, listing):
    """Compare the same graph before and after eliminating redundant accesses."""
    unproven = inspect(compiler, listing, "byte_ranges_test.atl", "-O2", "initial")
    windows = inspect(compiler, listing, "byte_ranges_test.atl", "-O2", "scalar")
    if len(live(unproven, "guarded_index", "branch")) != 2 or not live(unproven, "guarded_index", "element"):
        raise AssertionError("the two source guards should suffice before SSA optimization")
    for function in ("in_bounds", "proven_at"):
        if live(unproven, function, "branch") or not live(unproven, function, "element"):
            raise AssertionError(f"the contract on {function} should remove all runtime checks")
    if not unsigned_checks(windows, "changed_index") or not unsigned_checks(windows, "changed_end", ">"):
        raise AssertionError("a change to the index or endpoint needs a fresh comparison")
    # get_le is an ordinary ATL function. Count branches that actually
    # survive, including signed guards and tests of the optional tag.
    for function, guards, words in (("blocks", 1, 4), ("unsigned_pair", 2, 2)):
        if len(live(unproven, function, "branch")) <= guards or len(live(windows, function, "branch")) != guards:
            raise AssertionError(f"{function} still tests individual words inside a guarded block")
        if len(live(windows, function, "element")) != words:
            raise AssertionError(f"{function} lost a word access")
    for function in ("guarded", "overhang", "wrap_index", "wrapped_bound", "joined"):
        if not unsigned_checks(windows, function, ">"):
            raise AssertionError(f"lost a necessary range check in {function}")

    original = inspect(compiler, listing, "memory_test.atl", "-O0", "scalar")
    optimized = inspect(compiler, listing, "memory_test.atl", "-O3", "scalar")
    if not live(original, "local_store", "branch") or live(optimized, "local_store", "branch"):
        raise AssertionError("an exact field store should determine the subsequent comparison")
    if not live(optimized, "joined_store", "branch"):
        raise AssertionError("a conditional call can replace the field")

    def block_loads(graphs, function):
        return [row for row in live(graphs, function, "load") if "u128" in row or "u256" in row]

    if live(optimized, "masked_digit", "branch") or not live(optimized, "masked_digit", "element"):
        raise AssertionError("a masked index into the literal should need only a load")
    if len(unsigned_checks(optimized, "variable_digit")) != 1 or len(live(optimized, "variable_digit", "branch")) != 1:
        raise AssertionError("a dynamic view needs its length guard without an additional optional tag test")

    # Before inlining, the whole-array read belongs to the slice method.
    # A conditional binding can branch directly on the span checks.
    if not block_loads(original, "get_le"):
        raise AssertionError("the unoptimized window reader should load a complete array")
    for function in ("read_window", "window_fields"):
        checks = unsigned_checks(optimized, function, "<") + unsigned_checks(optimized, function, ">")
        if len(checks) != 2 or not live(optimized, function, "element") or block_loads(optimized, function):
            raise AssertionError(f"{function} should use the checked input without copying blocks")
        if len(live(optimized, function, "branch")) != len(checks):
            raise AssertionError(f"{function} should branch on bounds without rechecking the nullable tag")
    if not block_loads(original, "joined") or block_loads(optimized, "joined"):
        raise AssertionError("joined should write both parts straight to the return buffer")
    if not block_loads(optimized, "late_argument"):
        raise AssertionError("a later argument must not change the snapshot passed to a call")
    # Only the length is observable. The one field read was overwritten in
    # the private copy, so neither reading nor writing the payload is needed.
    if (not unsigned_checks(optimized, "change_window", "<")
            or len(live(optimized, "change_window", "branch")) != 1
            or live(optimized, "change_window", "element")):
        raise AssertionError("change_window should keep the length check and discard the payload access")

    # Compare the same four expanded calls on either side of the
    # scalar passes. At -O0 each at() is a separate function.
    expanded = inspect(compiler, listing, "memory_test.atl", "-O3", "initial")
    for graph, count in ((expanded, 4), (optimized, 2)):
        if len(unsigned_checks(graph, "pair_at")) != count or len(live(graph, "pair_at", "element")) != count:
            raise AssertionError(f"expected {count} upper bounds and element addresses in pair_at")
    for function in ("neighbors", "update_neighbors"):
        if len(live(optimized, function, "element")) != 2:
            raise AssertionError(f"{function} needs one address per distinct array and index version")
    if len(unsigned_checks(optimized, "invalidated")) != 2:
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

    for function in ("overwrite", "replace_on_both_paths", "save_constant", "save_result"):
        if removed_writes(function) != 1:
            raise AssertionError(f"a guaranteed overwrite left a redundant store in {function}")
    if removed_writes("loop_with_final_store") != 2:
        raise AssertionError("a loop with a guaranteed final overwrite retained a dead store")
    for function in ("observe_on_one_path", "replace_after_loop", "observe_between_stores"):
        if removed_writes(function):
            raise AssertionError(f"lost a potentially observable store in {function}")
    calls = {value for value, row in optimized["overwrite"] if row[0] == "direct"}
    inputs = {x.split("=")[1] for row in live(optimized, "overwrite", "load")
              for x in row if x.startswith("memory=")}
    if len(calls & inputs) != 1:
        raise AssertionError("only the mutating call should supply a new memory version")

    for level in ("-O0", "-O1", "-O3"):
        graphs = inspect(compiler, listing, "records_test.atl", level, "scalar")
        whole = [row for kind in ("load", "assign") for row in live(graphs, "move_x", kind)
                 if "u192" in row or any(x.startswith("memory=") for x in row)]
        if bool(whole) != (level == "-O0"):
            raise AssertionError(f"{level} unexpected storage for a local copy of three fields")
        if level == "-O0":
            continue
        for function in ("read_tag", "advance"):
            if not live(graphs, function, "element"):
                raise AssertionError(f"{level} {function} should read directly from the input")
            for kind in ("load", "assign", "clear"):
                if any(token.startswith("block[") for row in live(graphs, function, kind) for token in row):
                    raise AssertionError(f"{level} {function} still materializes the entire packet")


def check_profile(compiler, directory, binary, source, listing):
    """The same site is hit by both workers. Only one call to adjust is hot."""
    profile = directory / "training run.atlp"
    source.write_text("""// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import std.thread
import std.os.arguments as os

@pure
func adjust(x int64) int64 {
	v := x.wrap_mul(5)
	if x < 5 {
		return v.wrap_add(17)
	}
	return v.wrap_sub(1)
}

@pure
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
    for options in (("-D", "DIFFERENT"), ("-cpu", "amd64-v2")):
        expect_status([compiler, "obj", "-O3", *use, *options, "-o", directory / "bad.o", source], 1)
    source.write_text(source.read_text(encoding="utf-8").replace("4094", "4093"), encoding="utf-8", newline="\n")
    expect_status(build, 1)


def verify(compiler, work):
    directory = work / "optimizer"
    directory.mkdir(exist_ok=True)
    source = directory / "program.atl"
    source.write_text("".join(fixture(131)), encoding="utf-8", newline="\n")
    listing = directory / "program.ssa"
    for args in (
        ("ssa", "-stage", "unknown"),
        ("ssa", "-stage", "initial", "-stage", "final"),
        ("obj", "-stage", "final"),
        ("obj", "-target", "linux-arm64", "-cpu", "amd64-v2"),
        ("obj", "-cpu", "unknown"),
        ("obj", "-cpu", "baseline", "-cpu", "baseline"),
        ("ir", "-cpu", "amd64-v2"),
    ):
        expect_status([compiler, *args, "-o", listing, source], 1)
    # Checking alone does not inline. A captured callback must keep its
    # effects after replaying the inlined owner into the caller.
    callback = Path(__file__).parents[1] / "rejected" / "effects" / "inline_callback.atl"
    for level in ("-O2", "-O3"):
        command = [compiler, "obj", level, "-verify-ir", "-o", directory / "callback.o"]
        expect_status([*command, callback], 1)
        run([*command, "-D", "ACCEPT", callback])
    checks = Path(__file__).parent / "fixtures" / "verify"
    for suite in ("checks.atl", "amd64.atl", "conditions.atl", "bitwise.atl", "arithmetic.atl"):
        run([compiler, "test", "-force", "-O3", "-verify-ir", checks / suite])
    check_composition(compiler, listing)
    check_mutable_reuse(compiler, listing)
    check_floating(compiler, listing)
    check_algebra(compiler, listing)
    check_deletion(compiler, listing)
    check_induction(compiler, listing)
    check_expressions(compiler, listing)
    check_vector_shapes(compiler, listing)
    check_typed_joins(compiler, listing)
    check_divisions(compiler, listing)
    check_memory(compiler, listing)
    check_packing(compiler, listing)
    check_arguments(compiler, listing)
    check_switch_values(compiler, listing)
    run([compiler, "ssa", "-O3", "-stage", "scalar", "-verify-ir", "-o", listing, source])
    graphs = {re.sub(r"^atl_\d+_", "", s.splitlines()[0]): s
              for s in listing.read_text(encoding="utf-8").split("func ")[1:]}
    writes = re.findall(r" = assign .* \*s\d+\+\d+ dead", graphs["transmit"])
    if len(writes) != FIELD_COUNT:
        raise AssertionError("wide record lost independent store tracking")
    if any("memory=" in row and " = assign " in row for row in graphs["wide_local"].splitlines()):
        raise AssertionError("independent local fields failed to promote")
    original = directory / "original.o"
    verified = directory / "verified.o"
    binary = directory / ("app.exe" if sys.platform == "win32" else "app")
    visitors = Path(__file__).resolve().parents[1] / "attributes" / "sharing_test.atl"
    joins = visitors.parents[1] / "language" / "optimization" / "joins_test.atl"
    args = [compiler, "obj", "-test", "-O3"]
    run([*args, "-o", original, joins])
    run([*args, "-opt-report", "-o", verified, joins])
    if not filecmp.cmp(original, verified, shallow=False):
        raise AssertionError("printing source names in the report changed a release object")
    for mode in ("-release", "-debug"):
        run([compiler, "ssa", mode, "-O0", "-o", listing, source])
        check_joins(listing.read_text(encoding="utf-8"))
        for level in ("-O0", "-O1", "-O2", "-O3", "-Os"):
            run([compiler, "test", "-force", mode, level, "-verify-ir",
                 visitors.parents[1] / "language" / "optimization"])
            args = [compiler, "obj", mode, level]
            # The inline budget changes whether the visitor body has already
            # been lowered when the next generic wrapper binds its callback.
            run([*args, "-test", "-verify-ir", "-o", verified, visitors])
            run([*args, "-o", original, source])
            run([*args, "-verify-ir", "-o", verified, source])
            if not filecmp.cmp(original, verified, shallow=False):
                raise AssertionError(f"{mode} {level} verification changed the object")
            run([compiler, "link", verified, binary])
            run([binary])
    check_profile(compiler, directory, binary, source, listing)
    print("Verified profile-guided inlining, SSA joins, verifier neutrality and execution at all optimization levels")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

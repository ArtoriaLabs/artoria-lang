# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Exercise every failure edge in one function with interleaved lifetimes."""
import sys
from pathlib import Path

from native import run


def digest(actions):
    value = 0
    for action in actions:
        value = (value * 65599 + action) % (1 << 64)
    return value


def program(width):
    yield """// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

from std.errors import CommonError

var events uint64

@no_heap
func note(value uint64) {
	events = events.wrap_mul(65599).wrap_add(value)
}

struct Owner {
	var value uint64

	@no_heap
	func new(initial_value uint64, stop bool) {
		if stop {
			return_err CommonError.OutOfMemory
		}
		this.value = initial_value
	}

	@no_heap
	func destroy() {
		note(this.value)
	}
}

@no_heap
func visit(stop int32) Result {
"""
    normal = []
    failure = []
    guards = []
    expected = []
    for index in range(1, width + 1):
        # Fail inside the initializer, before its cleanup can be registered.
        expected.append(digest(failure[::-1] + guards[::-1]))
        kind = "scoped" if index % 2 else "pending"
        yield f"\t{kind} v{index} := Owner.new({index}, stop == {index})?\n"
        if kind == "pending":
            guards.append(index)
        else:
            normal.append(index)
            failure.append(index)
        if index % 3 == 0:
            yield f"\t@on_error defer note({width + index})\n"
            failure.append(width + index)
        if index % 5 == 0:
            yield f"\tdefer note({2 * width + index})\n"
            normal.append(2 * width + index)
            failure.append(2 * width + index)

    for index in guards:
        yield f"\tv{index}.destroy()\n"
    expected.append(digest(guards + normal[::-1]))
    yield "}\n\nfunc main() int32 {\n"
    yield f"\texpected := uint64[{width + 1}]{{\n"
    for value in expected:
        yield f"\t\t{value},\n"
    yield f"\t}}\n\tfor index, target in expected {{\n"
    yield f"""		i := int32.wrap(index)
		events = 0
		if visit(i.wrap_add(1)) is Result.Err(error) {{
			if i == {width} || !(error is CommonError.OutOfMemory) {{
				return 1
			}}
		}} else if i != {width} {{
			return 2
		}}
		if events != target {{
			println("cleanup mismatch at", i, events)
			return 3
		}}
	}}
	return 0
}}
"""


def verify(compiler, work):
    source = work / "cleanup.atl"
    source.write_text("".join(program(193)), encoding="utf-8")
    for mode in ("-release", "-debug"):
        run([compiler, "run", mode, "-cache", work / "cleanup-cache", source])
    print("Verified mixed cleanup order at every initializer and on success")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

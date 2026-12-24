# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Allow independent specializations and bound recursive expansion per request."""
import sys
from itertools import combinations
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


def requirements(depth):
    # Lexical scope changes at each alias. All the associated types still
    # descend from one specialization request.
    yield "from std.generics import Any\n"
    for level in range(depth):
        yield f"interface Layer{level} {{\n\ttype Item Next{level}\n}}\n"
        yield f"type Next{level} = Layer{level + 1}\n"
    yield f"interface Layer{depth} {{\n\ttype Item Any\n}}\n"


def subsets(values):
    for size in range(1, len(values) + 1):
        yield from map(frozenset, combinations(values, size))


def minimal(sets):
    return [s for s in sets if not any(t < s for t in sets)]


def formula(terms, inner, outer):
    return outer.join("(" + inner.join(sorted(term)) + ")" for term in terms)


def equivalent_constraints():
    # Each of three independent public methods can be present or absent.
    # Build both normal forms of every nonconstant monotone truth table.
    names = "ABC"
    for name in names:
        yield f"interface {name} {{\n\t@pure func read_{name.lower()}() bool\n}}\n"
    rows = [frozenset(), *subsets(names)]
    tables = []
    for terms in subsets(rows[1:]):
        if len(minimal(terms)) != len(terms):
            continue
        valid = {row for row in rows if any(t <= row for t in terms)}
        absent = [set(names) - row for row in rows if row not in valid]
        dnf = formula([row for row in rows if row in terms], " & ", " | ")
        cnf = formula(minimal(absent), " | ", " & ")
        number = len(tables)
        tables.append(valid)
        yield f"type Sum{number} = {dnf}\ntype Product{number} = {cnf}\n"
        yield f"@pure func accept{number}<T Sum{number}>() bool => true\n"

    # Check every valid implication in one translation unit. The negative
    # cases in tests/rejected/interfaces also check the diagnostic site.
    for source, inputs in enumerate(tables):
        yield f"@pure func forward{source}<T Product{source}>() bool {{\n"
        for target, accepted in enumerate(tables):
            if inputs <= accepted:
                yield f"\t_ = accept{target}<T>()\n"
        yield "\treturn true\n}\n"


def dependency_proofs(compiler, work):
    # Every concrete invocation uses int32. IntegerLike also admits enums,
    # so addition needs a stronger guarantee in the independent proof.
    app = work / "use"
    library = work / "sample"
    app.mkdir(exist_ok=True)
    library.mkdir(exist_ok=True)
    (app / "atl.mod").write_text("module use\nrequire ../sample\n", encoding="utf-8")
    (library / "atl.mod").write_text("module sample\n", encoding="utf-8")
    (library / "pair.atl").write_text("""from std.generics import Integer, IntegerLike
from std.contracts import always

struct Pair<T IntegerLike> {
	var first, second T

	@pure
	func left() T => this.first

	@always(T is Integer)
	@pure
	func sum() T => unchecked(this.first + this.second)

	@pure
	func total() T {
		if T is Integer {
			return this.sum()
		}
		return this.invalid()
	}

	@pure
	func add<U IntegerLike>(a, b U) U => unchecked(a + b)

	@pure
	func invalid() T => unchecked(this.first + this.second)
}

@pure
func invalid_free<T IntegerLike>(x T) T => unchecked(x + x)
""", encoding="utf-8")
    main = app / "main.atl"

    def select(expression):
        main.write_text(f"""import sample.pair

@pure
func main() int32 {{
	p := pair.Pair<int32>{{first: 0, second: 0}}
	return {expression}
}}
""", encoding="utf-8")

    cache = work / "proof-cache"
    select("unchecked(p.left() + p.sum())")
    run([compiler, "run", "-release", "-cache", cache, app])
    expect_status([compiler, "check", app], 1)

    # total() only calls invalid() on the abstract path. A traversal of
    # executable calls alone would silently accept its invalid body.
    for expression in ("p.total()", "p.invalid()", "p.add(p.first, p.second)", "pair.invalid_free(p.first)"):
        select(expression)
        expect_status([compiler, "build", "-release", "-cache", cache, "-o", work / "pair", app], 1)


def verify(compiler, work):
    dependency_proofs(compiler, work)

    source = work / "cartesian.atl"
    source.write_text("".join(program(100)), encoding="utf-8")
    run([compiler, "check", source])
    run([compiler, "run", "-release", "-cache", work / "matrix-cache", source])

    equivalent = work / "equivalent.atl"
    equivalent.write_text("".join(equivalent_constraints()), encoding="utf-8")
    run([compiler, "check", equivalent])

    nested = work / "requirements.atl"
    nested.write_text("".join(requirements(16)), encoding="utf-8")
    run([compiler, "check", nested])
    nested.write_text("".join(requirements(130)), encoding="utf-8")
    expect_status([compiler, "check", nested], 1)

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

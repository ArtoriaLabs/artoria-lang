# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Exercise vector scheduling with reproducible, independently evaluated expressions."""
import operator
from random import Random


OPERATIONS = {
    "+": operator.add,
    "-": operator.sub,
    "*": operator.mul,
    "^": operator.xor,
    "|": operator.or_,
    "&": operator.and_,
}


def compose(rng, mask, lhs, rhs):
    symbol = rng.choice(tuple(OPERATIONS))
    apply = OPERATIONS[symbol]
    text = f"({lhs[0]} {symbol} {rhs[0]})"
    values = [apply(a, b) & mask for a, b in zip(lhs[1], rhs[1], strict=True)]
    return text, values


def array(kind, values):
    return f"{kind}[{len(values)}]{{" + ", ".join(map(str, values)) + "}"


def kernel(rng, width, index):
    # Rotate across exact vectors, short and long tails, and high pressure.
    lanes = 128 // width
    size = (1, lanes - 1, lanes, lanes + 1, 31, 41, 64, 67, 97, 129)[index % 10]
    streams = 1 + index % 3
    constants = (4, 5, 6, 0, 1, 2, 3)[index % 7]
    kind = f"uint{width}"
    name = f"map_{width}_{index}"
    mask = (1 << width) - 1
    params, args, bindings, leaves = [], [], [], []
    for field in ("out", "x", "y")[:streams]:
        borrow = "@borrow_mut" if field == "out" else "@borrow"
        params.append(f"{borrow} {field} {kind}[{size}]")
        args.append(field)
        values = [rng.getrandbits(width) for _ in range(size)]
        bindings.append(f"\t{field} := {array(kind, values)}")
        leaves.append((field + "_value", values))
    factors = []
    for number in range(constants):
        param = f"factor_{number}"
        value = rng.getrandbits(width) | 1
        params.append(f"{param} {kind}")
        args.append(str(value))
        factors.append((param, [value] * size))

    yield f"@no_heap\nfunc {name}({', '.join(params)}) Result {{\n"
    yield f"\tfor i in int64(0)..{size} {{\n"
    for field in args[:streams]:
        yield f"\t\t{field}_value := {field}[i]?\n"

    # Visit an expensive right subtree first, then introduce invariant
    # operands. Some expressions intentionally share a non-leaf value.
    value = leaves[-1]
    for lhs in reversed(leaves[:-1]):
        value = compose(rng, mask, lhs, value)
    if index % 4 == 3:
        yield f"\t\tshared := unchecked({value[0]})\n"
        shared = ("shared", value[1])
        value = compose(rng, mask, shared, compose(rng, mask, shared, leaves[0]))
    factors.extend(rng.choices(leaves + factors, k=index % 6))
    if index % 3 == 1:
        while len(factors) > 1:
            factors.append(compose(rng, mask, factors.pop(0), factors.pop(0)))
    for rhs in factors:
        if index % 3 == 0:
            value = compose(rng, mask, rhs, value)
        else:
            value = compose(rng, mask, value, rhs)
    yield f"\t\tout[i]? = unchecked({value[0]})\n\t}}\n}}\n\n"

    yield f"@test @pure\nfunc check_{width}_{index}() Result {{\n"
    yield "\n".join(bindings) + "\n"
    yield f"\t{name}({', '.join(args)})?\n"
    yield f"\texpected := {array(kind, value[1])}\n"
    yield f"\tfor i in int64(0)..{size} {{\n"
    yield "\t\tassert(out[i]? == expected[i]?)?\n\t}\n}\n\n"


def generate(seed=48067, count=21):
    rng = Random(seed)
    yield "// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs\n// SPDX-License-Identifier: MIT\n\n"
    for width in (8, 16, 32, 64):
        for index in range(count):
            yield from kernel(rng, width, index)

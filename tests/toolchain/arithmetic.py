# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT AND BSD-3-Clause
#
# Time rounding cases adapted from Go. See tests/licenses/go.txt.
# Copyright 2009 The Go Authors. All rights reserved.
# https://github.com/golang/go/blob/8b66a5f5102d116d51deb9fcf0619e908ec192ac/src/time/time_test.go#L281-L389

"""Check wide products and absolute time rounding against unbounded integers."""

import datetime
import decimal
import json
import math
import random
import struct
import sys
from pathlib import Path

from native import run

SOURCE = Path(__file__).resolve().parent / "fixtures" / "arithmetic.atl"
SECOND = 10**9
EPOCH = (datetime.date(1970, 1, 1).toordinal() - 1) * 86400


def window(seconds, nanos, unit):
    total = (EPOCH + seconds) * SECOND + nanos
    down = total // unit * unit
    nearest = (total + unit // 2) // unit * unit
    return [seconds, nanos, unit, down - total, nearest - total]


def angles(rng):
    def bits(value):
        return int.from_bytes(struct.pack(">d", value), "big")

    # Cover every word alignment in large-argument reduction, the boundary
    # with the short path, and both signs of the largest finite input.
    samples = [math.nextafter(2**19, 0), 2**19, math.nextafter(2**19, math.inf), sys.float_info.max]
    samples.extend(math.ldexp(1 + rng.random(), exponent) for exponent in range(19, 1024))
    return [[bits(x), bits(math.sin(x)), bits(math.cos(x))] for value in samples for x in (value, -value)]


def boundaries():
    # A bit on either side of a rounding tie must change the last digit
    # even when 19 digits have already been accumulated by the parser.
    with decimal.localcontext() as ctx:
        ctx.prec = 1200
        for width, fmt, field, bias in ((4, ">f", 23, 127), (8, ">d", 52, 1023)):
            def exact(bits):
                value = struct.unpack(fmt, bits.to_bytes(width, "big"))[0]
                return decimal.Decimal.from_float(value)

            for base in (0, 1, bias, 2 * bias):
                for tail in (0, 1, (1 << field) - 2, (1 << field) - 1):
                    if base == 2 * bias and tail == (1 << field) - 1:
                        continue
                    bits = (base << field) + tail
                    midpoint = (exact(bits) + exact(bits + 1)) / 2
                    step = decimal.Decimal(1).scaleb(midpoint.as_tuple().exponent - 25)
                    for side in (-1, 0, 1):
                        expected = bits + (bits & 1 if side == 0 else int(side > 0))
                        yield [width, str(midpoint + side * step), expected]


def coefficients(rng):
    values = [-(1 << 127), (1 << 127) - 1, 0]
    values.extend(10**i + offset for i in range(39) for offset in (-1, 0, 1))
    values.extend(rng.randrange(-(1 << 127), 1 << 127) for _ in range(256))
    for coefficient in values:
        whole, fraction = divmod(abs(coefficient), 10**18)
        sign = "-" if coefficient < 0 else ""
        yield f"{sign}{whole}.{fraction:018}".rstrip("0").rstrip(".")


def verify(compiler, work):
    rng = random.Random(590)
    products = []
    windows = [window(-19012425939, 649146258, 7435029458905025217)]
    for i in range(4096):
        a, b = rng.getrandbits(64), rng.getrandbits(64)
        d = rng.getrandbits(1 + i % 64) or 1
        high = a % d
        q, r = divmod((high << 64) | b, d)
        products.append([a, b, d, a * b % d, a * b >> 64, high, q, r])
        # Include fractional and multi-century periods before and after year one.
        seconds = rng.randrange(-(2**63), 2**63)
        unit = rng.getrandbits(1 + i % 63) or 1
        windows.append(window(seconds, rng.randrange(SECOND), unit))

    corpus = work / "arithmetic.json"
    cases = dict(products=products, windows=windows, angles=angles(rng),
                 boundaries=list(boundaries()), coefficients=list(coefficients(rng)))
    corpus.write_text(json.dumps(cases), encoding="ascii")
    program = work / ("arithmetic.exe" if sys.platform == "win32" else "arithmetic")
    for mode in ("-release", "-debug"):
        run([compiler, "build", mode, "-o", program, SOURCE])
        run([program, corpus], timeout=15)
    print("Verified wide arithmetic, decimal and float conversions, angles and time rounding against Python")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

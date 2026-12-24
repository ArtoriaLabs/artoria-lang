# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Link a program against two independent libraries in either order."""

import struct
import sys
from pathlib import Path

from native import expect_status, run

SOURCE = Path(__file__).resolve().parent / "fixtures/objects"


def incomplete_tables(program):
    """Keep the target header intact and make one declared table run past its boundary."""
    data = bytearray(program.read_bytes())
    if data.startswith(b"\x7fELF"):
        # e_shoff fits in a signed file offset. Adding even one section header overflows.
        struct.pack_into("<Q", data, 40, (1 << 63) - 8)
    elif data.startswith(b"\xcf\xfa\xed\xfe"):
        # A load command must fit inside sizeofcmds even when the file has room.
        size, = struct.unpack_from("<I", data, 20)
        struct.pack_into("<I", data, 32 + 4, size + 8)
    else:
        # COFF counts auxiliary records in NumberOfSymbols. The last symbol
        # cannot claim the first bytes of the string table as an extra record.
        first, count = struct.unpack_from("<II", data, 8)
        end = first + count * 18
        data[end - 1] = 1
        yield data
        data[end - 1] = 0
        struct.pack_into("<I", data, end, 3)
    yield data


def verify(compiler, work, target=None, runner=()):
    directory = work / "objects"
    directory.mkdir(exist_ok=True)
    program = directory / "main.o"
    binary = directory / ("app.exe" if sys.platform == "win32" else "app")
    for mode in ("-release", "-debug"):
        options = [mode]
        if target:
            options.extend(["-target", target])
        run([compiler, "obj", *options, "-o", program, SOURCE])
        libraries = []
        for name in ("account", "rate"):
            obj = directory / (name + ".o")
            run([compiler, "obj", "-lib", *options, "-o", obj, SOURCE / (name + ".atl")])
            libraries.append(obj)
        for order in (libraries, reversed(libraries)):
            run([compiler, "link", program, *order, binary])
            run([*runner, binary])

    # A failed link must leave the previously published file runnable.
    expect_status([compiler, "link", program, *libraries, libraries[0], binary], 1)
    expect_status([compiler, "link", program, libraries[0], binary], 1)
    invalid = directory / "incomplete.o"
    for contents in incomplete_tables(program):
        invalid.write_bytes(contents)
        expect_status([compiler, "link", invalid, *libraries, binary], 1)
    run([*runner, binary])
    print("Verified cross-object calls, native imports, symbol resolution and table boundaries")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

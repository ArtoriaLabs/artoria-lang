# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Link a program against two independent libraries in either order."""

import sys
from pathlib import Path

from native import expect_status, run

SOURCE = Path(__file__).resolve().parent / "fixtures/objects"


def verify(compiler, work, target=None, runner=()):
    directory = work / "objects"
    directory.mkdir(exist_ok=True)
    runtime = compiler.parent
    if target:
        runtime = runtime / "targets" / target
    runtime = runtime / "runtime.o"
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
            run([compiler, "link", program, *order, runtime, binary])
            run([*runner, binary])

    # A failed link must leave the previously published file runnable.
    expect_status([compiler, "link", program, *libraries, libraries[0], runtime, binary], 1)
    expect_status([compiler, "link", program, libraries[0], runtime, binary], 1)
    run([*runner, binary])
    print("Verified cross-object calls, native imports and symbol resolution")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Compare two independent code generators and a native execution."""

import os
import shutil
import subprocess
import sys
from pathlib import Path

from native import expect_status, run

SOURCE = Path(__file__).resolve().parent / "fixtures"


def verify(compiler, work):
    directory = work / "backend with spaces"
    directory.mkdir(exist_ok=True)

    def build(source):
        executable = directory / source.stem
        if sys.platform == "win32":
            executable = executable.with_suffix(".exe")
        run([compiler, "build", "-o", executable, source])
        return executable

    source = SOURCE / "controller"
    plugin = SOURCE / "backends"
    board = build(plugin / "spark/backend.atl")
    cpu = build(plugin / "spark/cpu.atl")
    rom = directory / "controller.rom"
    ir = directory / "controller.air"
    emit = [compiler, "emit", "-target", "lab-spark", "-backend", board, "-o", rom]
    expected = 37
    expect_status([build(source)], expected)
    run([*emit, source])
    expect_status([cpu, rom], expected)
    # The backend receives manifest settings and enforces its own limits.
    expect_status([*emit, "-D", "SMALL_STACK", source], 1)
    expect_status([cpu, rom], expected)

    # The standalone IR reader and the subprocess protocol must agree.
    run([compiler, "ir", "-target", "lab-spark", "-o", ir, source])
    first = rom.read_bytes()
    run([board, ir, rom, "lab", "spark"])
    if rom.read_bytes() != first:
        raise RuntimeError("Saved and directly emitted IR compiled differently")

    # Unsupported instructions must leave the old image usable.
    expect_status([*emit, SOURCE / "standalone"], 1)
    expect_status([cpu, rom], expected)
    ir.write_bytes(ir.read_bytes()[:-1])
    expect_status([board, ir, rom, "lab", "spark"], 1)

    ts = build(plugin / "typescript.atl")
    outputs = []
    for name, entry in (("controller", source), ("device", source / "host.atl")):
        output = directory / (name + ".ts")
        run([compiler, "emit", "-target", "web-script", "-backend", ts, "-o", output, entry])
        outputs.append(output)
    node = shutil.which("node")
    if node and not os.environ.get("ATL_DARLING"):
        version = subprocess.check_output([node, "-p", "process.versions.node"], text=True, timeout=10)
        if int(version.split(".")[0]) >= 24:
            for output in outputs:
                actual = subprocess.check_output([node, output], text=True, timeout=10)
                if int(actual) != expected:
                    raise RuntimeError(f"Unexpected TypeScript result {actual!r} from {output}")
            print("Verified TypeScript execution")
    print("Verified external code generation and Spark execution")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Check independent ATL objects against direct builds and real instruction execution."""

import filecmp
import platform
import shutil
import sys
from pathlib import Path

from native import expect_status, run

SOURCE = Path(__file__).resolve().parent / "fixtures"
MACHINES = {"amd64": "x86_64", "arm64": "aarch64", "riscv64": "riscv64"}
PROGRAMS = {"controller": 37, "standalone": 0, "numeric": 0}


def executor(machine):
    if not sys.platform.startswith("linux"):
        return None
    if machine == platform.machine():
        return []
    emulator = shutil.which("qemu-" + machine)
    return [emulator] if emulator else None


def verify(compiler, work):
    directory = work / "cross"
    directory.mkdir(exist_ok=True)
    for arch, machine in MACHINES.items():
        target = "linux-" + arch
        runner = executor(machine)
        for name, status in PROGRAMS.items():
            for mode in ("release", "debug"):
                source = SOURCE / name
                options = ["-target", target, "-" + mode]
                binary = directory / f"{target}-{name}-{mode}"
                obj = binary.with_suffix(".o")
                linked = binary.with_suffix(".linked")
                run([compiler, "build", *options, "-o", binary, source])
                run([compiler, "obj", *options, "-o", obj, source])
                run([compiler, "link", obj, "-", linked])
                if not filecmp.cmp(binary, linked, shallow=False):
                    raise RuntimeError(f"Object link differs from direct build of {binary}")
                if runner is not None:
                    binary.chmod(0o755)
                    expect_status([*runner, binary], status)
        action = "linking and execution" if runner is not None else "linking only"
        print(f"Verified {target} standalone {action}")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

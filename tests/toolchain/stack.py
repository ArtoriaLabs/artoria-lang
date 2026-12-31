# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Check native frame accounting through the driver, cache and linker."""

import re
import shutil
import subprocess
import sys
from pathlib import Path

from native import expect_status, run

SOURCE = Path(__file__).resolve().parent / "fixtures" / "stacks"


def rejected(command):
    try:
        run(command, capture=True)
    except subprocess.CalledProcessError as failure:
        if failure.returncode == 1 and b"E3306" in failure.stdout + failure.stderr:
            return
        raise
    raise RuntimeError(f"Expected a stack diagnostic from {command}")


def peaks(compiler, mode, source):
    report = run([compiler, "stack-report", mode, source], capture=True).stdout
    roots = re.findall(rb"^(main|callback) #\d+ entry=\d+ peak=(\d+) bytes", report, re.M)
    if len(roots) != 2 or len(dict(roots)) != 2:
        raise RuntimeError(report.decode(errors="replace"))
    by_kind = dict(roots)
    return int(by_kind[b"main"]), int(by_kind[b"callback"])


def check_finite_tail(compiler, folder):
    source = SOURCE.parent / "finite_tail.atl"
    program = folder / ("tail.exe" if sys.platform == "win32" else "tail")
    listing = folder / "tail.ssa"
    for mode in ("-debug", "-O1", "-O2", "-O3", "-Os"):
        # Frame reuse must be safe independently of optimization. With
        # RESET, reaching 15 restarts an infinite sequence through -1.
        rejected([compiler, "check", mode, "-D", "RESET", source])
        result = run([compiler, "stack-report", mode, "-verify-stack", source], capture=True)
        proof = re.search(rb"max steps=(\d+) retained per step=(\d+)", result.stdout)
        if proof is None or tuple(map(int, proof.groups())) != (21_474_836_469_990, 0):
            raise AssertionError(f"{mode} failed to prove bounded tail recursion")
        if mode == "-debug":
            continue
        result = run([compiler, "ssa", mode, "-verify-ir", "-opt-report", "-o", listing, source], capture=True)
        if not re.search(rb"^opt hallo .*\bdeleted-loops=1\b", result.stdout + result.stderr, re.M):
            raise AssertionError(f"{mode} did not delete the finite tail loop")
        # A regression must fail promptly even if a report is misleading.
        run([compiler, "build", mode, "-o", program, source])
        if run([program], capture=True, timeout=10).stdout.strip() != b"0":
            raise AssertionError(f"{mode} changed the result of the tail call")


def verify(compiler, work):
    folder = work / "stacks"
    folder.mkdir(parents=True, exist_ok=True)
    check_finite_tail(compiler, folder)
    source = folder / "main.atl"
    manifest = folder / "atl.mod"
    binary = folder / ("program.exe" if sys.platform == "win32" else "program")
    obj = folder / "program.o"
    linked = binary.with_name("linked" + binary.suffix)
    cache = folder / "cache"
    shutil.copyfile(SOURCE / "main.atl", source)
    # The first file in directory order is deliberately not the entry.
    shutil.copyfile(SOURCE / "display.atl", folder / "display.atl")
    for mode in ("-debug", "-O3"):
        manifest.write_text("module example\n", encoding="utf-8")
        main, callback = peaks(compiler, mode, source)
        if not 0 < main < 65536:
            raise RuntimeError(f"Self-tail recursion retained frames ({main} bytes)")
        build = [compiler, "build", mode, "-cache", cache, "-o", binary]
        # A dead caller still introduces a concrete stack contract.
        for target in ([source], ["-all", folder]):
            rejected([compiler, "check", mode, "-D", "SMALL_CONTRACT", *target])
        # The extra root must be checked even if main never invokes it.
        rejected([*build, "-D", "RECURSE", source])
        for command in ("check", "obj", "asm"):
            output = [] if command == "check" else ["-o", obj]
            rejected([compiler, command, mode, *output, "-D", "RECURSE", source])
        run([*build, source])
        expect_status([binary], callback & 127)
        run([compiler, "obj", mode, "-o", obj, source])
        run([compiler, "link", obj, linked])
        if linked.read_bytes() != binary.read_bytes():
            raise RuntimeError("Stack metadata changed during separate linking")
        # Mutate only the manifest. The limit is enforced without a flag,
        # including when a cached binary from the previous build exists.
        for ceiling in (main, main - 1, main):
            manifest.write_text(f"module example\nstack_size {ceiling}\n", encoding="utf-8")
            for command in (
                [compiler, "check", mode, source],
                [compiler, "check", mode, "-all", folder],
                [*build, source],
            ):
                if ceiling < main:
                    rejected(command)
                else:
                    run(command)
            expect_status([binary], callback & 127)
    print("Verified task roots, frame reuse, stack ceilings and separate linking")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

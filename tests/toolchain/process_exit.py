# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Returning from main must terminate the entire process, including live workers."""

import os
import sys
from pathlib import Path

from native import expect_status, run

FIXTURE = "tests/toolchain/fixtures/process_exit.atl"
SOURCE = Path(__file__).resolve().parents[2] / FIXTURE


def verify(compiler, work, mode, flags=(), target=None, runner=()):
    options = ["-" + mode, *flags]
    if target:
        options.extend(["-target", target])
    name = "process-exit.exe" if sys.platform == "win32" else "process-exit"
    binary = work / name
    run([compiler, "build", *options, "-o", binary, SOURCE])
    binary.chmod(0o755)
    expect_status([*runner, binary], 37, timeout=10)
    host = "macos" if os.environ.get("ATL_DARLING") == "1" else sys.platform
    print(f"Verified process exit with a live worker ({target or host}, {mode})")


if __name__ == "__main__":
    for build_mode in ("release", "debug"):
        verify(Path(sys.argv[1]), Path(sys.argv[2]), build_mode)

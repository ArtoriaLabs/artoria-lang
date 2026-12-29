# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Provider selection, reachability and lifecycle on a supported host."""

import os
import subprocess
import sys
from pathlib import Path

from native import run

SOURCE = Path(__file__).resolve().parent / "fixtures/providers"


def invoke(command, status=0):
    try:
        result = run(command, capture=True)
    except subprocess.CalledProcessError as error:
        result = error
    if result.returncode != status:
        raise RuntimeError(f"{command} returned {result.returncode}, expected {status}: "
                           f"{result.stdout} {result.stderr}")
    # Darling combines the output streams and logs failed commands directly.
    if result.stdout is None and os.environ.get("ATL_DARLING") == "1":
        return None
    return (result.stdout + result.stderr).decode().splitlines()


def check_platform_imports(compiler, work):
    source = work / "thread_import.atl"
    for module, supported, excluded in (
        ("std.os.windows.threads", "windows-amd64", "linux-amd64"),
        ("std.os.linux.threads", "linux-arm64", "android-arm64"),
        ("std.os.posix.pthreads", "macos-arm64", "linux-arm64"),
    ):
        source.write_text(
            f"from {module} import wait\n"
            "@no_heap\n"
            "func join_thread(handle uint64) {\n"
            "\tunsafe {\n"
            "\t\twait(handle)\n"
            "\t}\n"
            "}\n",
            encoding="utf-8",
        )
        invoke([compiler, "check", "-target", supported, source])
        lines = invoke([compiler, "check", "-target", excluded, source], 1)
        if lines is not None and not any("E3226" in line and module in line and excluded in line for line in lines):
            raise AssertionError(f"missing platform diagnostic for {module} on {excluded} in {lines}")


def verify(compiler, work):
    check_platform_imports(compiler, work)
    binary = work / ("providers.exe" if sys.platform == "win32" else "providers")

    def build(source, *features):
        flags = [arg for feature in features for arg in ("-D", feature)]
        run([compiler, "build", "-verify-ir", "-o", binary, *flags, SOURCE / source])

    build("main.atl")
    lines = invoke([binary])
    if lines != ["power start", "timer start", "timer stop", "power stop"]:
        raise AssertionError(f"unexpected lifecycle order {lines}")
    build("main.atl", "FAIL_START")
    lines = invoke([binary], 1)
    if lines is not None and lines != ["power start", "timer start", "power stop"]:
        raise AssertionError(f"failed subsystem was not unwound correctly {lines}")
    build("main.atl", "MANUAL")
    if invoke([binary]):
        raise AssertionError("manual lifecycle ran automatic hooks")

    for option, reason in (("UNBOUND", "board.clock.ticks"), ("RESET", "board.clock.reset"),
                           ("MISMATCH", "incompatible signature"), ("CYCLE", "circular subsystem")):
        lines = invoke([compiler, "check", "-D", option, SOURCE], 1)
        if lines is not None and not any(reason in line for line in lines):
            raise AssertionError(f"expected {reason}, got {lines}")

    for options, status in (([], 17), (["UNBOUND"], 23)):
        build("query.atl", *options)
        if invoke([binary], status):
            raise AssertionError("an availability query ran a lifecycle hook")
    lines = invoke([compiler, "explain", SOURCE, "board.clock"])
    if not any("board.clock.ticks from board.timer" in line for line in lines):
        raise AssertionError(f"missing provider path {lines}")

    # A custom console must replace both streams on a supported OS.
    build("custom.atl", "CAPTURE", "NO_HEAP")
    if invoke([binary]):
        raise AssertionError("custom console leaked output to the host")
    build("custom.atl", "CAPTURE", "BUFFERED")
    if invoke([binary]):
        raise AssertionError("buffered console leaked output to the host")
    lines = invoke([compiler, "check", "-D", "CAPTURE", "-D", "BUFFERED", "-D", "NO_HEAP",
                    SOURCE / "custom.atl"], 1)
    if lines is not None and not any("E3301" in line and "custom.atl" in line for line in lines):
        raise AssertionError(f"missing allocation diagnostic on the application caller in {lines}")
    # An assertion with a message can be the only console use.
    build("custom.atl", "CAPTURE", "MESSAGE")
    if invoke([binary]):
        raise AssertionError("assertion bypassed the custom console")
    build("custom.atl", "CAPTURE", "MANUAL", "CALL_HOOK")
    invoke([binary])
    invoke([compiler, "check", "-D", "CAPTURE", "-D", "CALL_HOOK", SOURCE / "custom.atl"], 1)
    # Count live blocks across nested, forwarded and failing switch arms.
    build("subjects.atl", "TRACK_HEAP")
    invoke([binary])
    build("columns.atl", "TRACK_HEAP")
    invoke([binary])
    # A read-only replacement can re-export a differently named operation.
    # Reaching a missing operation must not silently pick the host version.
    build("image.atl", "VIRTUAL_FILES")
    invoke([binary])
    image = SOURCE / "image.atl"
    lines = invoke([compiler, "explain", "-D", "VIRTUAL_FILES", image, "std.platform.files"])
    if not any("read_into from board.rom" in line for line in lines):
        raise AssertionError(f"unexpected file provider {lines}")
    lines = invoke([compiler, "check", "-D", "VIRTUAL_FILES", "-D", "WRITE", image], 1)
    if lines is not None and not any("missing provider" in line and "std.platform.files.write_bytes" in line for line in lines):
        raise AssertionError(f"unavailable file write did not identify its caller {lines}")
    print("Verified providers, lifecycle ordering and manual control")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

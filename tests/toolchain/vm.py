# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Linux side of scripts/test-vm.py. The archive arrives on standard input."""

import fcntl
import filecmp
import json
import os
import shutil
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path

ROOT = Path("/var/tmp") / f"atl-test-vm-{os.getuid()}"
WORK = ROOT / "run"
CACHE = ROOT / "cache"
# Darling creates a root-owned overlay workdir next to the prefix.
# Keep that one empty workdir outside the disposable source tree.
PREFIX = ROOT / "darling"
LIMIT = 128 * 1024 * 1024


def test(target, config):
    from native import run

    compiler = WORK / target / "atl"
    compiler.chmod(0o755)
    cache = CACHE / target
    cache.mkdir(parents=True, exist_ok=True)
    print(f"Testing {target}")

    def atl(*args):
        run([compiler, *args], timeout=180)

    paths = config["paths"]
    if not paths:
        dest = WORK / (target + "-native")
        atl("bootstrap", "-o", dest, WORK)
        if not filecmp.cmp(compiler, dest / "atl", shallow=False):
            raise RuntimeError(f"{target} native compiler differs from cross-build")
        compiler = dest / "atl"
        atl("check", WORK / "src/compiler")
        atl("check", "-runtime", WORK / "src/runtime")

    for name in paths or ["tests"]:
        source = WORK / name
        if source.is_relative_to(WORK / "tests/rejected"):
            folder = source if source.is_dir() else source.parent
            atl("run", "-cache", cache, WORK / "tests/toolchain/diagnostics",
                "--", folder, WORK / "src/stdlib")
            continue
        for mode in config["modes"]:
            print(target, mode, name)
            force = ["-force"] if config["force"] else []
            atl("test", "-" + mode, *force, "-cache", cache, source)

    if not paths:
        import arithmetic
        import cleanup
        import encoding
        import network
        import specialization

        atl("run", "-cache", cache, WORK / "tests/toolchain/diagnostics",
            "--", WORK / "tests/rejected", WORK / "src/stdlib")
        scratch = WORK / (target + "-checks")
        scratch.mkdir()
        for check in (arithmetic, cleanup, encoding, network, specialization):
            check.verify(compiler, scratch)
    print(f"{target} passed")


def run_suite(config):
    with tarfile.open(fileobj=sys.stdin.buffer, mode="r|gz") as tar:
        tar.extractall(WORK, filter="data")
    os.chdir(WORK)
    sys.path.insert(0, str(WORK / "tests/toolchain"))
    for target in config["targets"]:
        home = Path(tempfile.mkdtemp(dir=WORK, prefix=target + "-home-"))
        os.environ["HOME"] = str(home)
        if target == "linux":
            os.environ.pop("ATL_DARLING", None)
            test(target, config)
            continue

        # Fresh prefix for each run. The user's default Darling session
        # must never be shared with these tests or shut down by this runner.
        os.environ["DPREFIX"] = str(PREFIX)
        os.environ["ATL_DARLING"] = "1"
        try:
            test(target, config)
        finally:
            close_darling()


def close_darling():
    if PREFIX.is_dir():
        env = dict(os.environ, DPREFIX=str(PREFIX))
        subprocess.run(["darling", "shutdown"], env=env, timeout=20, stdin=subprocess.DEVNULL)
        shutil.rmtree(PREFIX)


def main(config):
    marker = ROOT / ".atl-test-vm"
    try:
        ROOT.mkdir(mode=0o700)
        marker.touch()
    except FileExistsError:
        if ROOT.resolve() != ROOT or ROOT.stat().st_uid != os.getuid() or not marker.is_file():
            raise RuntimeError(f"Refusing to use unmanaged {ROOT}")

    # Keep the source path stable for ATL's dependency cache. Only one
    # invocation may own it. Reclaim interrupted work on the next run.
    with marker.open() as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        close_darling()
        if WORK.exists():
            shutil.rmtree(WORK)
        if config["clean"]:
            if CACHE.exists():
                shutil.rmtree(CACHE)
            print("VM test workspace and caches cleared")
            return
        WORK.mkdir()
        try:
            run_suite(config)
        finally:
            os.chdir(ROOT)
            shutil.rmtree(WORK)
            size = sum(p.stat().st_size for p in CACHE.rglob("*") if p.is_file())
            if size > LIMIT:
                shutil.rmtree(CACHE)
                print("Cleared test cache above 128 MiB")
            else:
                print(f"Retained {size / 1048576:.1f} MiB of test cache")


if __name__ == "__main__":
    main(json.loads(sys.argv[1]))

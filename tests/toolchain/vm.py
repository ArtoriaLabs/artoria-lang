# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Linux side of scripts/test-vm.py. The archive arrives on standard input."""

import fcntl
import filecmp
import hashlib
import importlib
import json
import os
import select
import shutil
import subprocess
import sys
import tarfile
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from itertools import batched
from pathlib import Path

ROOT = Path("/var/tmp") / f"atl-test-vm-{os.getuid()}"
WORK = ROOT / "run"
CACHE = ROOT / "cache"
ANDROID = ROOT / "android"
# Darling creates a root-owned overlay workdir next to the prefix.
# Keep that one empty workdir outside the disposable source tree.
PREFIX = ROOT / "darling"
CACHE_BUDGET = 128 * 1024 * 1024
MAX_IDLE = 7 * 24 * 60 * 60
TOOLCHAIN = (
    "arithmetic", "cleanup", "compression_streams", "database", "encoding", "incremental", "network", "objects",
    "optimizer", "providers", "specialization", "stack", "standalone", "backends",
)


def test(target, config):
    import process_exit
    from native import run

    print(f"Testing {target}")
    paths = config["paths"]
    full = not paths
    seed = WORK / target
    (seed / "atl").chmod(0o755)
    # The SDK path participates in ATL's cache key. A focused run can
    # reuse a full suite's results when it installs the seed at that path.
    sdk = WORK / (target + "-native")
    compiler = sdk / "atl"
    if paths:
        seed.rename(sdk)
    else:
        run([seed / "atl", "bootstrap", "-o", sdk, WORK], timeout=180)
        if not filecmp.cmp(seed / "atl", compiler, shallow=False):
            raise RuntimeError(f"{target} native compiler differs from cross-build")

    # Keep a compiler's artifacts and their dependency indexes together.
    # Touch the directory even on a fully cached run, independent of atime.
    with compiler.open("rb") as binary:
        fingerprint = hashlib.file_digest(binary, "sha256").hexdigest()
    cache = CACHE / f"{target}-{fingerprint}"
    cache.mkdir(parents=True, exist_ok=True)
    os.utime(cache)

    def atl(*args, timeout=180):
        run([compiler, *args], timeout=timeout)

    def diagnostics(folder):
        # Run the binary directly so a timeout stops it before workspace
        # cleanup. Each pair checks both variants in both modes on every target.
        program = WORK / (target + "-diagnostics")
        if not program.is_file():
            atl("build", "-O2", "-cache", cache, "-o", program, WORK / "tests/toolchain/diagnostics")
        files = sorted(p.relative_to(folder).as_posix() for p in folder.rglob("*.atl"))
        if not files:
            raise RuntimeError(f"Empty diagnostic corpus in {folder}")

        # Bound silent failures to one batch, even under Darling where the
        # shell buffers output. Only the Linux checks run concurrently.
        def verify(batch):
            run([program, folder, WORK / "src/stdlib", *batch], timeout=120)
            return batch

        workers = 1 if target == "macos" else min(2, len(os.sched_getaffinity(0)))
        print(f"{target} checking {len(files)} diagnostic pairs, concurrency {workers}")
        done = 0
        with ThreadPoolExecutor(max_workers=workers) as pool:
            for batch in pool.map(verify, batched(files, 16)):
                done += len(batch)
                print(f"{target} diagnostics {done}/{len(files)} through {batch[-1]}")

    if config["cross"]:
        import cross

        for guest in config["cross"]:
            system, arch = guest.split("-")
            if system == "android":
                import android

                runner = android.executor(ANDROID, arch, config["fetch_android"], WORK / guest)
            else:
                runner = cross.executor(cross.MACHINES[arch])
            cross.hosted(compiler, WORK, cache, guest, runner, config)
        return

    # Give each top-level suite its own timeout and flush its output
    # before starting the next one. Include any tests at the root too.
    if full:
        atl("check", WORK / "src/compiler")
        root = WORK / "tests"
        entries = {p.relative_to(root).parts[0] for p in root.rglob("*_test.atl")}
        if not entries:
            raise RuntimeError("No test entries")
        paths = [f"tests/{name}" for name in sorted(entries)] + [process_exit.FIXTURE]
    checks = list(TOOLCHAIN) if full else []
    if full and target == "linux":
        checks.append("cross")
    for name in paths:
        source = WORK / name
        if source.parent == WORK / "tests/toolchain" and source.suffix == ".py":
            if source.stem not in TOOLCHAIN and not (target == "linux" and source.stem == "cross"):
                raise ValueError(f"Unsupported {target} toolchain check {name}")
            checks.append(source.stem)
            continue
        if source.is_relative_to(WORK / "tests/rejected"):
            folder = source if source.is_dir() else source.parent
            diagnostics(folder)
            continue
        for mode in config["modes"]:
            print(target, mode, name)
            if name == process_exit.FIXTURE:
                process_exit.verify(compiler, sdk, mode, config["flags"])
                continue
            force = ["-force"] if config["force"] else []
            atl("test", "-" + mode, *config["flags"], *force, "-cache", cache, source)

    if full:
        diagnostics(WORK / "tests/rejected")
    if checks:
        scratch = WORK / (target + "-checks")
        scratch.mkdir()
        for check in checks:
            print(target, check)
            importlib.import_module(check).verify(compiler, scratch)
    print(f"{target} passed")


def receive(config):
    """Resume only a matching archive. No tests run until its digest agrees."""
    offset = config["offset"]
    size = config["size"]
    archive = ROOT / f"upload-{config['sha256']}.partial"
    if offset and (not archive.is_file() or archive.stat().st_size != offset):
        raise RuntimeError("Previous VM upload is no longer available")
    fd = sys.stdin.fileno()
    with archive.open("ab" if offset else "xb") as output:
        while offset < size:
            # A lost connection can leave the SSH pipe open indefinitely.
            chunk = b""
            if select.select([fd], [], [], 18)[0]:
                chunk = os.read(fd, min(65536, size - offset))
            if not chunk:
                output.flush()
                print(f"ATL-RESUME {offset}", flush=True)
                raise SystemExit(75)
            output.write(chunk)
            offset += len(chunk)
    try:
        with archive.open("rb") as source:
            if hashlib.file_digest(source, "sha256").hexdigest() != config["sha256"]:
                raise RuntimeError("VM upload checksum mismatch")
            source.seek(0)
            with tarfile.open(fileobj=source, mode="r|gz") as tar:
                tar.extractall(WORK, filter="data")
    finally:
        archive.unlink()


def run_suite(config):
    receive(config)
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


def prune_cache():
    # Keep the most recently used build of each target warm. Reclaim
    # inactive builds first, never flush every test for a single overage.
    now = time.time()
    groups = []
    size = 0
    for folder in CACHE.glob("*"):
        if folder.is_dir():
            used = sum(p.stat().st_blocks * 512 for p in folder.iterdir())
            groups.append((folder.stat().st_mtime, folder, used))
            size += used

    groups.sort()
    newest = {}
    for _, folder, _ in groups:
        target = folder.name.partition("-")[0]
        newest[target] = folder
    for last_use, folder, used in groups:
        if folder in newest.values():
            continue
        if size <= CACHE_BUDGET and now - last_use <= MAX_IDLE:
            break
        shutil.rmtree(folder)
        size -= used
    print(f"Retained {size / 1048576:.1f} MiB of test cache")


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
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit("Another ATL test run owns the VM workspace") from None
        close_darling()
        if not config["offset"]:
            for archive in ROOT.glob("upload-*.partial"):
                archive.unlink()
        if WORK.exists():
            shutil.rmtree(WORK)
        if config["clean"]:
            for folder in (CACHE, ANDROID):
                if folder.exists():
                    shutil.rmtree(folder)
            print("VM test workspace and caches cleared")
            return
        WORK.mkdir()
        try:
            run_suite(config)
        finally:
            os.chdir(ROOT)
            shutil.rmtree(WORK)
            prune_cache()


if __name__ == "__main__":
    main(json.loads(sys.argv[1]))

# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Cross-build a seed and run ATL tests on the Linux VM and under Darling."""

import argparse
import hashlib
import json
import os
import shlex
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CONNECTION = ROOT / ".local-private/linux-vm/nl-vm.md"
RUNNER = ROOT / "tests/toolchain/vm.py"
LINUX_GUESTS = ("arm64", "riscv64", "loong64")


def ssh_command(host):
    options = ["ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=15",
               "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=5"]
    if host:
        return [*options, host]

    # Read the existing connection as arguments. Never execute the Markdown.
    if not CONNECTION.is_file():
        raise SystemExit(f"Supply --host SSH_ALIAS or add the VM connection in {CONNECTION}")
    lines = CONNECTION.read_text(encoding="utf-8").splitlines()
    line = next((line for line in lines if line.startswith("ssh ")), None)
    if not line:
        raise SystemExit(f"Expected an ssh command in {CONNECTION}")
    words = iter(shlex.split(line)[1:])
    for word in words:
        if word in ("-i", "-p", "-o"):
            value = next(words).replace("$env:USERPROFILE", str(Path.home()))
            options.extend([word, value])
        elif word.startswith("-") or host:
            raise ValueError(f"Unexpected SSH argument in {CONNECTION}")
        else:
            host = word
    if not host:
        raise ValueError(f"Missing SSH host in {CONNECTION}")
    return [*options, host]


def package(stream, build, compiler, targets):
    with tarfile.open(fileobj=stream, mode="w:gz", compresslevel=1) as tar:
        tar.add(ROOT / "LICENSE", "LICENSE")
        tar.add(ROOT / "licenses", "licenses")
        for folder in ("src", "tests", "examples"):
            for source in (ROOT / folder).rglob("*"):
                path = source.relative_to(ROOT)
                if any(part.startswith(".") for part in path.parts):
                    continue
                if source.suffix in {".atl", ".mod", ".py", ".proto", ".txt", ".s", ".go"} and source.is_file():
                    tar.add(source, str(path))
        for target in targets:
            sdk = build / target
            print(f"Building {target} seed", flush=True)
            subprocess.run([compiler, "bootstrap", "-target", target + "-amd64",
                            "-o", sdk, ROOT], check=True, cwd=ROOT)
            tar.add(sdk, target)
    stream.seek(0)


def transfer(ssh, config, stream):
    """Resume a stalled upload only when the remote runner confirms its offset."""
    if not config["clean"]:
        config["sha256"] = hashlib.file_digest(stream, "sha256").hexdigest()
        config["size"] = stream.seek(0, os.SEEK_END)
    runner = RUNNER.read_text(encoding="utf-8")
    command = 'if [ "$(id -u)" = 0 ]; then set -- runuser -u nobody --; else set --; fi\n'
    offset = 0
    for attempt in range(4):
        stream.seek(offset)
        guest = shlex.join(["python3", "-B", "-u", "-c", runner, json.dumps(dict(config, offset=offset))])
        args = [*ssh, command + 'exec "$@" ' + guest]
        resume = None
        with subprocess.Popen(args, stdin=stream, stdout=subprocess.PIPE) as process:
            for line in process.stdout:
                if line.startswith(b"ATL-RESUME ") and line[11:].strip().isdigit():
                    resume = int(line[11:])
                else:
                    sys.stdout.buffer.write(line)
                    sys.stdout.buffer.flush()
        if process.returncode != 75 or resume is None:
            return process.returncode
        if attempt == 3 or not offset <= resume < config["size"]:
            raise SystemExit(f"VM upload stopped at {resume} of {config['size']} bytes")
        offset = resume
        print(f"Resuming VM upload at {offset} of {config['size']} bytes", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("paths", nargs="*", help="ATL paths or native checks like tests/toolchain/objects.py, default full suite")
    parser.add_argument("--compiler", type=Path, default=ROOT / ".local-build/toolchain/atl")
    parser.add_argument("--host", help="OpenSSH destination instead of the private VM configuration")
    parser.add_argument("--target", default="both",
                        choices=["linux", "macos", "both", *LINUX_GUESTS, "cross",
                                 "android", "android-amd64", "android-arm64"],
                        help="both selects the AMD64 hosts, cross the Linux guests, android both Android guests")
    parser.add_argument("--fetch-android", action="store_true",
                        help="download missing pinned Bionic runtimes to the VM for Android tests")
    parser.add_argument("--mode", choices=["release", "debug", "both"], default="both")
    parser.add_argument("--opt", choices=["O0", "O1", "O2", "O3", "Os"],
                        help="override the default optimization level in each mode")
    parser.add_argument("--verify-ir", action="store_true", help="check SSA definitions and uses")
    parser.add_argument("--verify-stack", action="store_true", help="require verified task stacks for selected ATL tests")
    parser.add_argument("--force", action="store_true", help="rerun unchanged ATL tests")
    parser.add_argument("--clean", action="store_true", help="remove only this runner's VM files and exit")
    args = parser.parse_args()
    paths = []
    for name in args.paths:
        path = Path(name).resolve()
        if not path.exists() or not path.is_relative_to(ROOT / "tests"):
            parser.error(f"Expected a path under tests, got {name}")
        paths.append(path.relative_to(ROOT).as_posix())

    cross = []
    if args.target == "cross" or args.target in LINUX_GUESTS:
        guests = LINUX_GUESTS if args.target == "cross" else [args.target]
        cross = ["linux-" + arch for arch in guests]
        targets = ["linux"]
    elif args.target.startswith("android"):
        cross = ["android-amd64", "android-arm64"] if args.target == "android" else [args.target]
        targets = ["linux"]
    else:
        targets = ["linux", "macos"] if args.target == "both" else [args.target]
    if cross and any(path.endswith(".py") for path in paths):
        parser.error("Toolchain scripts require a native VM target (linux, macos or both)")
    modes = ["release", "debug"] if args.mode == "both" else [args.mode]
    flags = ["-" + args.opt] if args.opt else []
    if args.verify_ir:
        flags.append("-verify-ir")
    if args.verify_stack:
        flags.append("-verify-stack")
    config = dict(targets=targets, cross=cross, modes=modes, paths=paths, flags=flags,
                  force=args.force, clean=args.clean, fetch_android=args.fetch_android)
    # Execute tests as an ordinary account even on VMs reached via a root login.
    ssh = ssh_command(args.host)
    scratch = ROOT / ".local-tmp"
    scratch.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=scratch) as directory:
        with tempfile.TemporaryFile(dir=directory) as stream:
            if not args.clean:
                compiler = args.compiler.resolve()
                if os.name == "nt" and not compiler.suffix:
                    compiler = compiler.with_suffix(".exe")
                package(stream, Path(directory), compiler, targets)
            raise SystemExit(transfer(ssh, config, stream))


if __name__ == "__main__":
    main()

# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Build standalone ATL distributions from source with a recent ATL compiler."""

import gzip
import hashlib
import platform
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from concurrent.futures import ThreadPoolExecutor
from functools import partial
from pathlib import Path

from .version import SOURCE

TARGETS = (
    "windows-amd64", "windows-arm64",
    "linux-amd64", "linux-arm64", "linux-riscv64", "linux-loong64",
    "macos-amd64", "macos-arm64",
)


def host_target():
    system = {"win32": "windows", "linux": "linux", "darwin": "macos"}.get(sys.platform)
    machine = platform.machine().lower()
    arch = {"x86_64": "amd64", "aarch64": "arm64", "loongarch64": "loong64"}.get(machine, machine)
    return f"{system}-{arch}"


HOST = host_target()


def archive_name(target):
    suffix = "zip" if target.startswith("windows-") else "tar.gz"
    return f"atl-{target}.{suffix}"


def contents(directory):
    for source in sorted(directory.rglob("*")):
        if source.is_file():
            yield source, source.relative_to(directory).as_posix()


# Keep host timestamps, user names and filesystem permissions out of archives.
def windows_zip(directory, path):
    with zipfile.ZipFile(path, "w") as archive:
        for source, name in contents(directory):
            entry = zipfile.ZipInfo(name)
            entry.create_system = 3
            entry.external_attr = 0o100644 << 16
            archive.writestr(entry, source.read_bytes(), compress_type=zipfile.ZIP_DEFLATED)


def unix_tar(directory, path):
    with (
        path.open("wb") as output,
        gzip.GzipFile(filename="", fileobj=output, mode="wb", mtime=0, compresslevel=6) as stream,
        tarfile.open(mode="w", fileobj=stream, format=tarfile.USTAR_FORMAT) as archive,
    ):
        for source, name in contents(directory):
            entry = tarfile.TarInfo(name)
            entry.mode = 0o755 if name == "atl" else 0o644
            entry.size = source.stat().st_size
            with source.open("rb") as data:
                archive.addfile(entry, data)


def archive_target(work, target):
    directory = work / target
    path = work / archive_name(target)
    if target.startswith("windows-"):
        windows_zip(directory, path)
    else:
        unix_tar(directory, path)
    return path


def verify_version(native, version):
    executable = native / ("atl.exe" if sys.platform == "win32" else "atl")
    expected = f"atl version: {version} {HOST.replace('-', '/')}"
    for command in ("version", "--version"):
        result = subprocess.run(
            [executable, command], cwd=native, check=True, stdout=subprocess.PIPE, text=True
        )
        if result.stdout.rstrip("\n") != expected:
            raise RuntimeError(f"Expected {expected} from atl {command}, got {result.stdout!r}")
    print(f"Verified {expected}")


def install_native(output, destination, version):
    # Refresh only the project-local toolchain. A seed on PATH or passed
    # with --compiler may be shared by several checkouts.
    with tempfile.TemporaryDirectory(dir=output) as directory:
        staged = Path(directory)
        shutil.unpack_archive(output / archive_name(HOST), staged)
        verify_version(staged, version)
        shutil.copytree(staged, destination, dirs_exist_ok=True)
        # An old net.atl would hide net/export.atl after an in-place upgrade.
        # Remove the old file only if the new archive omits it.
        for entry in (staged / "stdlib").rglob("export.atl"):
            direct = entry.parent.with_suffix(".atl")
            if not direct.exists():
                (destination / direct.relative_to(staged)).unlink(missing_ok=True)


def build(compiler, root, output, version):
    if HOST not in TARGETS:
        raise RuntimeError(f"Unsupported release host {sys.platform} on {platform.machine()}.")
    stamp = (root / SOURCE).read_bytes()
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=output) as directory:
        work = Path(directory)
        subprocess.run([compiler, "bootstrap", "-O3", "-all", "-o", work, root], cwd=root, check=True)
        for target in TARGETS:
            shutil.copyfile(root / "LICENSE", work / target / "LICENSE")
            for notice in (root / "licenses").iterdir():
                if notice.suffix != ".txt" and notice.name != "README.md":
                    continue
                installed = work / target / "stdlib" / "licenses" / notice.name
                if not installed.is_file() or installed.read_bytes() != notice.read_bytes():
                    raise RuntimeError(f"{target} is missing the matching {notice.name} notice")
            library = work / target / Path(SOURCE).relative_to("src")
            if library.read_bytes() != stamp:
                raise RuntimeError(f"{target} contains a mismatched standard library version")
        verify_version(work / HOST, version)
        # Each target owns its directory and output. map keeps the checksums
        # in TARGETS order regardless of which archive finishes first.
        with ThreadPoolExecutor(max_workers=len(TARGETS)) as pool:
            archives = list(pool.map(partial(archive_target, work), TARGETS))
        checksums = work / "SHA256SUMS"
        with checksums.open("w", encoding="ascii", newline="\n") as manifest:
            for path in archives:
                digest = hashlib.sha256(path.read_bytes()).hexdigest()
                print(f"{digest}  {path.name}", file=manifest)
        for path in [*archives, checksums]:
            path.replace(output / path.name)
    print(f"Release assets in {output}")
    return (output / "SHA256SUMS").read_bytes()


def assets(directory, checksums):
    result = {}
    for line in checksums.decode("ascii").splitlines():
        digest, name = line.split("  ")
        if Path(name).name != name:
            raise RuntimeError("Invalid release asset path.")
        data = (directory / name).read_bytes()
        if digest != hashlib.sha256(data).hexdigest():
            raise RuntimeError(f"Release checksum mismatch for {name}.")
        result[name] = data
    if result.keys() != {archive_name(target) for target in TARGETS}:
        raise RuntimeError("Release checksums do not cover all targets.")
    result["SHA256SUMS"] = checksums
    return result

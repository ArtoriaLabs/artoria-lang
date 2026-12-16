# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Build standalone ATL distributions from source with a recent ATL compiler."""

import gzip
import hashlib
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path

from .version import SOURCE

TARGETS = ("windows-amd64", "linux-amd64", "macos-amd64")
HOST = {"win32": "windows-amd64", "linux": "linux-amd64", "darwin": "macos-amd64"}.get(sys.platform)


def archive_name(target):
    suffix = "zip" if target == "windows-amd64" else "tar.gz"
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
    for other in TARGETS:
        if other == target:
            continue
        for name in ("runtime.o", "runtime-mem.o"):
            included = directory / "targets" / other / name
            if included.read_bytes() != (work / other / name).read_bytes():
                raise ValueError(f"{target} has a mismatched {name} for {other}")
    path = work / archive_name(target)
    if target == "windows-amd64":
        windows_zip(directory, path)
    else:
        unix_tar(directory, path)
    return path


def verify_version(native, version):
    executable = native / ("atl.exe" if sys.platform == "win32" else "atl")
    result = subprocess.run(
        [executable, "version"], cwd=native, check=True, stdout=subprocess.PIPE, text=True
    )
    expected = f"atl version: {version} {HOST.replace('-', '/')}"
    if result.stdout.rstrip("\n") != expected:
        raise RuntimeError(f"Expected {expected}, got {result.stdout!r}")
    print(f"Verified {expected}")


def install_native(output, destination, version):
    # Refresh only the project-local toolchain. A seed on PATH or passed
    # with --compiler may be shared by several checkouts.
    with tempfile.TemporaryDirectory(dir=output) as directory:
        staged = Path(directory)
        shutil.unpack_archive(output / archive_name(HOST), staged)
        verify_version(staged, version)
        shutil.copytree(staged, destination, dirs_exist_ok=True)
        # Direct files shadow directory modules. Preserve unrelated files,
        # including direct modules explicitly shipped alongside export.atl.
        for entry in (staged / "stdlib").rglob("export.atl"):
            direct = entry.parent.with_suffix(".atl")
            if not direct.exists():
                (destination / direct.relative_to(staged)).unlink(missing_ok=True)


def build(compiler, root, output, version):
    if HOST is None:
        raise RuntimeError(f"Unsupported release host {sys.platform}.")
    stamp = (root / SOURCE).read_bytes()
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=output) as directory:
        work = Path(directory)
        for target in TARGETS:
            subprocess.run(
                [compiler, "bootstrap", "-target", target, "-o", work / target, root], cwd=root, check=True
            )
            shutil.copyfile(root / "LICENSE", work / target / "LICENSE")
            library = work / target / Path(SOURCE).relative_to("src")
            if library.read_bytes() != stamp:
                raise RuntimeError(f"{target} contains a mismatched standard library version")
        verify_version(work / HOST, version)
        archives = [archive_target(work, target) for target in TARGETS]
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

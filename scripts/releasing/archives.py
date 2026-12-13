"""Build standalone ATL distributions from source with a recent ATL compiler."""

import gzip
import hashlib
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path

TARGETS = ("windows-amd64", "linux-amd64", "macos-amd64")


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
        included = directory / "targets" / other / "runtime.o"
        if included.read_bytes() != (work / other / "runtime.o").read_bytes():
            raise ValueError(f"{target} has a mismatched runtime for {other}")
    if target == "windows-amd64":
        path = work / f"atl-{target}.zip"
        windows_zip(directory, path)
    else:
        path = work / f"atl-{target}.tar.gz"
        unix_tar(directory, path)
    return path


def build(compiler, root, output):
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=output) as directory:
        work = Path(directory)
        for target in TARGETS:
            subprocess.run(
                [compiler, "bootstrap", "-target", target, "-o", work / target, root], cwd=root, check=True
            )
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
    if len(result) != len(TARGETS):
        raise RuntimeError("Release checksums do not cover all targets.")
    result["SHA256SUMS"] = checksums
    return result

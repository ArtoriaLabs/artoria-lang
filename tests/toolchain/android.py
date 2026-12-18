# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Run Linux-hosted QEMU with the Android dynamic loader and Bionic."""

import base64
import hashlib
import os
import shutil
import struct
import subprocess
import tempfile
import urllib.request
import zipfile
from pathlib import Path

REVISION = "070571b455076f77a01c7b07154a15e545d2b428"
SOURCE = f"https://android.googlesource.com/platform/prebuilts/runtime/+/{REVISION}/mainline/runtime/apex"
ARCHIVES = {
    "arm64": ("arm64", "83bf0dce249728dae48149b80d28b48115c54adad95a352120d58a6ac669d1fc"),
    "amd64": ("x86_64", "11c91be1e1f1fe19af790a0c3a6f9db6e8e36d0ab74e403aabb3b81bbe31bdd9"),
}


LINKER_CONFIG = """# Only this sysroot's Bionic libraries are visible to the test loader.
dir.test = /var/tmp

[test]
namespace.default.isolated = true
namespace.default.search.paths = /apex/com.android.runtime/${LIB}/bionic
namespace.default.permitted.paths = /apex/com.android.runtime/${LIB}/bionic
"""


def extract(content, root, digest):
    if hashlib.sha256(content).hexdigest() != digest:
        raise RuntimeError("Android runtime checksum mismatch")
    with tempfile.TemporaryDirectory(dir=root.parent) as temporary:
        work = Path(temporary)
        archive = work / "runtime.apex"
        archive.write_bytes(content)
        with zipfile.ZipFile(archive) as package:
            image = Path(package.extract("apex_payload.img", work))
        sysroot = work / "sysroot"
        apex = sysroot / "apex/com.android.runtime"
        libraries = ("libc.so", "libdl.so", "libdl_android.so", "libm.so")
        for name in ["bin/linker64", *("lib64/bionic/" + lib for lib in libraries)]:
            target = apex / name
            target.parent.mkdir(parents=True, exist_ok=True)
            # No mount and no privileged access. Extract only the files
            # needed by this target, then discard the archive and image.
            subprocess.run(["debugfs", "-R", f"dump /{name} extracted", image], check=True, cwd=work)
            (work / "extracted").replace(target)
            target.chmod(0o700 if name.startswith("bin/") else 0o600)
            link = sysroot / "system" / name.replace("bionic/", "")
            link.parent.mkdir(parents=True, exist_ok=True)
            link.symlink_to(os.path.relpath(target, link.parent))
        (sysroot / "linkerconfig").mkdir()
        (sysroot / "linkerconfig/ld.config.txt").write_text(LINKER_CONFIG, encoding="ascii")
        sysroot.rename(root)


def runtime(cache, arch, fetch):
    abi, digest = ARCHIVES[arch]
    root = cache / REVISION / abi
    if root.is_dir():
        return root
    if not fetch:
        raise RuntimeError(f"Missing Android runtime for {arch}. Prepare it with --fetch-android.")
    root.parent.mkdir(parents=True, exist_ok=True)
    url = f"{SOURCE}/com.android.runtime-{abi}.apex?format=TEXT"
    with urllib.request.urlopen(url, timeout=120) as response:
        data = base64.b64decode(response.read())
    extract(data, root, digest)
    return root


def executor(cache, arch, fetch, temporary):
    machine = "aarch64" if arch == "arm64" else "x86_64"
    emulator = shutil.which("qemu-" + machine)
    if not emulator:
        raise RuntimeError(f"Android execution requires qemu-{machine}")
    # QEMU provides the Android loader, but no device /data/local/tmp.
    return [emulator, "-L", runtime(cache, arch, fetch), "-E", f"TMPDIR={temporary}"]


def inspect(binary):
    """Check that Bionic can map the image on either page size."""
    data = binary.read_bytes()
    if data[:6] != b"\x7fELF\x02\x01" or struct.unpack_from("<H", data, 16)[0] != 3:
        raise RuntimeError(f"{binary} is not an ELF64 PIE")
    start = struct.unpack_from("<Q", data, 32)[0]
    stride, count = struct.unpack_from("<HH", data, 54)
    loader = None
    dynamic = None
    protected = None
    for index in range(count):
        kind, flags, file, address, _, length, size, alignment = struct.unpack_from(
            "<IIQQQQQQ", data, start + index * stride
        )
        if kind == 1:  # PT_LOAD
            if alignment < 16384 or (file - address) % 16384 or flags & 3 == 3:
                raise RuntimeError(f"Invalid Android load segment {index} in {binary}")
        elif kind == 3:
            loader = data[file:file + length]
        elif kind == 2:
            dynamic = range(address, address + size)
        elif kind == 0x6474E552:
            protected = range(address, address + size)
    if loader != b"/system/bin/linker64\0":
        raise RuntimeError(f"Unexpected Android loader {loader!r}")
    if not protected or not dynamic or dynamic[0] not in protected or dynamic[-1] not in protected:
        raise RuntimeError(f"Dynamic table in {binary} must be covered by GNU RELRO")

# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Compare incremental and cold native builds across edits and checkouts."""
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory

from native import run


def write(file, source):
    file.parent.mkdir(parents=True, exist_ok=True)
    file.write_text(source, encoding="utf-8")


def build(compiler, source, cache, destination, *flags, hit=None):
    command = [compiler, "build", "-timings", "-cache", cache, *flags, "-o", destination, source]
    try:
        result = run(command, capture=True)
    except subprocess.CalledProcessError as error:
        raise AssertionError(error.stdout + error.stderr) from error
    log = result.stdout + result.stderr
    if hit is not None and (b"cache hit" in log) != hit:
        raise AssertionError(f"Expected cache hit={hit} for {source} {flags}, got {log!r}")
    return destination.read_bytes()


def exercise(compiler, root):
    original = root / "source"
    copy = root / "moved 计数"
    cache = root / "shared"
    first = original / "game"
    second = copy / "game"
    write(first / "atl.mod", "module game\nrequire ../engine\n")
    write(first / "main.atl", """from engine.core import score
func main() int32 {
	println(score())
	return 0
}
""")
    write(original / "engine/atl.mod", "module engine\n")
    write(original / "engine/core.atl", """@pure
func score() int32 {
	return 42
}
""")
    shutil.copytree(original, copy)
    out = root / "game.exe"
    moved = root / "elsewhere/renamed.exe"
    expected = build(compiler, first, cache, out, hit=False)
    if build(compiler, second, cache, moved, hit=True) != expected:
        raise AssertionError("Relocating the checkout changed the release program")
    # Even same-length damage must not be used as an object or executable.
    artifact = next(p for p in cache.iterdir() if p.is_file() and p.suffix in ("", ".exe", ".o"))
    data = bytearray(artifact.read_bytes())
    data[len(data) // 2] ^= 1
    artifact.write_bytes(data)
    if build(compiler, second, cache, moved, hit=False) != expected:
        raise AssertionError("Damaged cache entry survived a rebuild")
    next(cache.glob("*.deps")).write_bytes(b"truncated")
    if build(compiler, first, cache, out, hit=False) != expected:
        raise AssertionError("Truncated dependency graph changed the result")

    build(compiler, first, cache, out, "-debug", hit=False)
    debug = build(compiler, second, cache, moved, "-debug", hit=False)
    if debug != build(compiler, second, root / "clean", out, "-debug"):
        raise AssertionError("Debug locations still refer to the previous checkout")
    build(compiler, first, cache, out, "-O2", hit=False)
    build(compiler, second, cache, moved, "-O2", hit=True)

    dependency = copy / "engine/core.atl"
    before = dependency.stat()
    write(dependency, dependency.read_text(encoding="utf-8").replace("42", "43"))
    os.utime(dependency, ns=(before.st_atime_ns, before.st_mtime_ns))
    edited = build(compiler, second, cache, moved, hit=False)
    if edited == expected or edited != build(compiler, second, root / "cold", out):
        raise AssertionError("A same-timestamp dependency edit used stale code")
    if b"43" not in run([moved], capture=True).stdout:
        raise AssertionError("Edited program did not use its own dependency")

    # Concurrent writers must leave a coherent entry even if their logical
    # project names coincide and their dependency contents differ.
    if os.environ.get("ATL_DARLING") != "1":
        def compile_copy(i):
            source = first if i % 2 == 0 else second
            image = build(compiler, source, root / "race", root / f"copy{i}.exe")
            if image != (expected if i % 2 == 0 else edited):
                raise AssertionError("Concurrent build mixed two project revisions")

        with ThreadPoolExecutor(max_workers=4) as pool:
            list(pool.map(compile_copy, range(8)))
        compile_copy(8)
        compile_copy(9)


def verify(compiler, work):
    with TemporaryDirectory(dir=work) as directory:
        exercise(compiler, Path(directory))
    print("Verified relocated checkouts, cache recovery and incremental output")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

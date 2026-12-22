# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Build and run a board simulation using a compiler without an SDK."""

import shutil
import sys
from pathlib import Path

from native import expect_status, run

SOURCE = Path(__file__).parent.resolve() / "fixtures" / "standalone"


def verify(compiler, work):
    isolated = work / "no sdk"
    isolated.mkdir(exist_ok=True)
    tool = isolated / compiler.name
    shutil.copy2(compiler, tool)
    binary = isolated / ("board.exe" if sys.platform == "win32" else "board")
    cache = isolated / "cache"
    sdk = isolated / "stdlib"
    sdk.mkdir(exist_ok=True)
    manifest = sdk / "atl.mod"
    for mode in ("-release", "-debug"):
        build = [tool, "build", mode, "-cache", cache, "-o", binary, SOURCE]
        # Exercise translation, then the cached object or executable.
        for _ in range(2):
            run(build)
            run([binary])
        # A present but broken SDK must invalidate the old negative lookup.
        manifest.write_text("module std\n", encoding="utf-8")
        try:
            expect_status(build, 1)
        finally:
            manifest.unlink()
        run(build)
        run([binary])
    print("Verified a standalone image without SDK files")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

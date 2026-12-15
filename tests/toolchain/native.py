# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Run an ATL toolchain or one of its test binaries on the selected platform."""
import os
import subprocess
from pathlib import Path


def run(command, *, timeout=60):
    if os.environ.get("ATL_DARLING") == "1":
        args = [
            "/Volumes/SystemRoot" + str(arg.resolve()) if isinstance(arg, Path) else arg
            for arg in command
        ]
        command = ["darling", "shell", *args]
    subprocess.run(command, check=True, timeout=timeout)

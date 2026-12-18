# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Run an ATL toolchain or one of its test binaries on the selected platform."""
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path


def run(command, *, timeout=60):
    if os.environ.get("ATL_DARLING") != "1":
        return subprocess.run(command, check=True, timeout=timeout)

    args = [
        "/Volumes/SystemRoot" + str(arg.resolve()) if isinstance(arg, Path) else arg
        for arg in command
    ]
    # Darling can start a background service on first use. Let it inherit
    # neither the SSH connection nor a pipe whose reader waits for EOF.
    with tempfile.TemporaryFile() as log:
        try:
            return subprocess.run(
                ["darling", "shell", *args],
                stdin=subprocess.DEVNULL,
                stdout=log,
                stderr=subprocess.STDOUT,
                check=True,
                timeout=timeout,
            )
        finally:
            log.seek(0)
            shutil.copyfileobj(log, sys.stdout.buffer)


def expect_status(command, expected):
    try:
        result = run(command)
        code = result.returncode
    except subprocess.CalledProcessError as exc:
        code = exc.returncode
    if code != expected:
        raise RuntimeError(f"{command} exited with {code}, expected {expected}")

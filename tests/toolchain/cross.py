# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Check independent ATL objects against direct builds and real instruction execution."""

import filecmp
import platform
import re
import shutil
import subprocess
import sys
from pathlib import Path

import android
import arm64_images
import firmware
import objects
import process_exit
from native import expect_status, run

SOURCE = Path(__file__).resolve().parent / "fixtures"
MACHINES = {"amd64": "x86_64", "arm64": "aarch64", "riscv64": "riscv64", "loong64": "loongarch64"}
PROGRAMS = {"controller": 37, "standalone": 0, "numeric": 0, "motion": 0, "kernel": 0}


def executor(machine):
    if not sys.platform.startswith("linux"):
        return None
    if machine == platform.machine():
        return []
    emulator = shutil.which("qemu-" + machine)
    if not emulator:
        return None
    sysroot = Path("/usr") / f"{machine}-linux-gnu"
    return [emulator, "-L", sysroot] if sysroot.is_dir() else [emulator]


def linked_program(compiler, directory, target, source, mode):
    options = ["-target", target, "-" + mode]
    suffix = ".exe" if target.startswith("windows-") else ""
    binary = directory / f"{target}-{source.name}-{mode}{suffix}"
    obj = binary.with_suffix(".o")
    linked = binary.with_suffix(".linked" + suffix)
    run([compiler, "build", *options, "-o", binary, source])
    run([compiler, "obj", *options, "-o", obj, source])
    run([compiler, "link", obj, linked])
    if not filecmp.cmp(binary, linked, shallow=False):
        raise RuntimeError(f"Object link differs from direct build of {binary}")
    return binary


def check_source_ranges(binary):
    """Use a separate DWARF reader to check relocated code and line ranges."""
    reader = shutil.which("readelf")
    if not reader:
        return
    listing = subprocess.check_output(
        [reader, "--debug-dump=info", "--debug-dump=decodedline", binary],
        text=True, errors="replace",
    )
    raw = subprocess.check_output(
        [reader, "--debug-dump=rawline", binary], text=True, errors="replace",
    )
    files = {int(index): Path(path).name for index, path in
             re.findall(r"^\s*(\d+)\s+\d+\s+\d+\s+\d+\s+(.+\.atl)$", raw, re.MULTILINE)}
    rows = [(file, int(line), int(pc, 16)) for file, line, pc in
            re.findall(r"([^/\\\s]+\.atl)\s+(\d+)\s+(0x[0-9a-fA-F]+)", listing)]
    found = set()
    for entry in listing.split("(DW_TAG_subprogram)")[1:]:
        fields = dict(re.findall(r"DW_AT_(\w+)\s+:\s+(\S+)", entry.split("Abbrev Number:")[0]))
        start = int(fields["low_pc"], 0)
        end = start + int(fields["high_pc"], 0)
        declaration = int(fields["decl_line"])
        file = files[int(fields["decl_file"])]
        inside = [(line, pc) for name, line, pc in rows if start <= pc < end and name == file]
        if not inside or inside[0] != (declaration, start):
            raise AssertionError(f"{binary} has inconsistent source positions for {fields['name']}")
        # A one-line library method can have a single source position.
        if file == "main.atl" and fields["name"] in {"main", "update"}:
            if not any(line > declaration for line, _ in inside):
                raise AssertionError(f"{binary} has no body positions for {fields['name']}")
            found.add(fields["name"])
    if not {"main", "update"}.issubset(found):
        raise AssertionError(f"{binary} is missing controller debug information")


def native_libraries(compiler, directory, target, runner):
    """Link two independent libraries with shared C imports."""
    source = SOURCE / "kernel"
    for mode in ("release", "debug"):
        files = []
        for name in ("client", "numbers", "system"):
            options = ["-lib"] if files else []
            obj = directory / f"{target}-{name}.o"
            run([compiler, "obj", *options, "-target", target, "-" + mode, "-o", obj, source / f"{name}.atl"])
            files.append(obj)
        binary = directory / f"{target}-native"
        for libraries in (files[1:], reversed(files[1:])):
            run([compiler, "link", files[0], *libraries, binary])
            if runner is not None:
                binary.chmod(0o755)
                run([*runner, binary])


def desktop_images(compiler, directory):
    root = SOURCE.parents[2]
    runner = executor("aarch64")
    for system, inspect in (("windows", arm64_images.pe), ("macos", arm64_images.macho)):
        target = system + "-arm64"
        for name, status in PROGRAMS.items():
            if name == "kernel":
                continue
            for mode in ("release", "debug"):
                binary = linked_program(compiler, directory, target, SOURCE / name, mode)
                entry, regions, exit_slot = inspect(binary.read_bytes(), False)
                if runner is not None:
                    arm64_images.execute_fixture(runner, binary, entry, regions, exit_slot, status)
        app = linked_program(compiler, directory, target, root / "src/compiler", "release")
        inspect(app.read_bytes(), True)
        print(f"Verified {target} standalone and hosted images")


def verify(compiler, work):
    directory = work / "cross"
    directory.mkdir(exist_ok=True)
    for arch, machine in MACHINES.items():
        target = "linux-" + arch
        runner = executor(machine)
        native_libraries(compiler, directory, target, runner)
        for name, status in PROGRAMS.items():
            for mode in ("release", "debug"):
                binary = linked_program(compiler, directory, target, SOURCE / name, mode)
                if mode == "debug" and name == "controller":
                    check_source_ranges(binary)
                if runner is not None:
                    binary.chmod(0o755)
                    expect_status([*runner, binary], status)
        action = "linking and execution" if runner is not None else "linking only"
        print(f"Verified {target} standalone {action}")
    for arch in android.ARCHIVES:
        target = "android-" + arch
        binary = linked_program(compiler, directory, target, SOURCE / "kernel", "release")
        android.inspect(binary)
        # Both targets use ELF and the same instruction set. They still
        # need distinct loaders, startup code and library names.
        foreign = directory / f"linux-{arch}-numbers.o"
        expect_status([compiler, "link", binary.with_suffix(".o"), foreign, binary], 1)
    desktop_images(compiler, directory)
    firmware.verify(compiler, directory, linked_program)


def rebuild(compiler, root, directory, target, runner, options):
    """Rebuild the same compiler object and image inside the guest."""
    guest = directory / "atl"
    source = root / "src/compiler"
    standard = root / "src/stdlib"
    cross = directory / "compiler.o"
    native = directory / "compiler.native"
    run([compiler, "obj", "-target", target, *options, source, cross, standard])
    run([compiler, "link", cross, guest])
    if target.startswith("android-"):
        android.inspect(guest)
    guest.chmod(0o755)
    run([*runner, guest, "obj", *options, source, native, standard], timeout=180)
    if not filecmp.cmp(cross, native, shallow=False):
        raise RuntimeError(f"{target} rebuilt a different compiler object")
    rebuilt = directory / "rebuilt"
    run([*runner, guest, "link", native, rebuilt])
    if not filecmp.cmp(guest, rebuilt, shallow=False):
        raise RuntimeError(f"{target} rebuilt a different compiler image")
    print(f"Verified {target} compiler object and executable")


def hosted(compiler, root, cache, target, runner, config):
    if runner is None:
        raise RuntimeError(f"Missing QEMU runner for {target}")
    directory = root / target
    directory.mkdir()
    if not config["paths"]:
        objects.verify(compiler, directory, target, runner)
        native_libraries(compiler, directory, target, runner)
        rebuild(compiler, root, directory, target, runner, config["flags"])
    for mode in config["modes"]:
        count = 0
        for index, name in enumerate(config["paths"] or ["tests", process_exit.FIXTURE]):
            if name == process_exit.FIXTURE:
                process_exit.verify(compiler, directory, mode, config["flags"], target, runner)
                count += 1
                continue
            source = root / name
            output = directory / f"{mode}-{index}"
            # The runner executes every binary below. ATL's -force only
            # affects the native test runner and is invalid with -c.
            run([compiler, "test", "-c", "-" + mode, *config["flags"], "-target", target,
                 "-cache", cache, "-o", output, source], timeout=180)
            binaries = [output] if source.is_file() else sorted(p for p in output.rglob("*") if p.is_file())
            if not binaries:
                raise RuntimeError(f"No {target} test programs for {source}")
            for binary in binaries:
                binary.chmod(0o755)
                run([*runner, binary])
                count += 1
        print(f"Verified {count} {mode} test programs on {target}")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

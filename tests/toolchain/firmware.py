# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Boot independent freestanding images when system QEMU is available."""

import platform
import shutil
import struct
import subprocess
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from native import expect_status, run

SOURCE = Path(__file__).resolve().parent / "fixtures/firmware"
MESSAGE = b"ATL boot OK\n"
BOARDS = {"amd64": "x86_64", "arm64": "aarch64", "riscv64": "riscv64"}


def pc_rom(folder, entry):
    # Only the reset ROM uses GNU binutils. The compiler emits the whole
    # application including its stack and entry point on every host.
    obj = folder / "pc.o"
    rom = folder / "pc.rom"
    run(["as", "--64", "--defsym", f"ENTRY={entry}", "-o", obj, SOURCE / "pc.s"])
    run(["objcopy", "-j", ".text", "-O", "binary", obj, rom])
    return rom.name


def boot(machine, image):
    emulator = shutil.which("qemu-system-" + machine)
    if not emulator:
        return False
    command = [emulator, "-nodefaults", "-display", "none", "-monitor", "none",
               "-m", "128M", "-no-reboot", "-no-shutdown"]
    loader = "loader,file=" + image.name
    if machine == "x86_64":
        if platform.machine().lower() not in ("x86_64", "amd64") or not all(
            shutil.which(name) for name in ("as", "objcopy")
        ):
            return False
        entry = struct.unpack_from("<Q", image.read_bytes(), 24)[0]
        rom = pc_rom(image.parent, entry)
        command.extend(["-machine", "pc", "-bios", rom, "-debugcon", "stdio", "-device", loader])
    else:
        command.extend(["-machine", "virt", "-serial", "stdio", "-device", loader + ",cpu-num=0"])
        command.extend(["-cpu", "cortex-a53"] if machine == "aarch64" else ["-bios", "none"])

    # main returns to an idle loop. Stop just this emulator after the
    # guest writes a complete line. A boot failure must never hang CI.
    with tempfile.TemporaryFile() as errors, ThreadPoolExecutor(max_workers=1) as reader:
        with subprocess.Popen(command, cwd=image.parent, stdin=subprocess.DEVNULL,
                              stdout=subprocess.PIPE, stderr=errors) as process:
            output = reader.submit(process.stdout.read, len(MESSAGE))
            try:
                output.result(timeout=10)
            except TimeoutError:
                pass
            finally:
                process.kill()
                process.wait(timeout=5)
            actual = output.result(timeout=5)
            if actual != MESSAGE:
                errors.seek(0)
                raise RuntimeError(f"Boot of {image} returned {actual!r}\n{errors.read().decode(errors='replace')}")
    return True


def reject_invalid_settings(compiler, folder):
    entry = folder / "main.atl"
    entry.write_text("@pure func main() int32 => 0\n", encoding="utf-8")
    manifest = folder / "atl.mod"
    origin = "image_base 0x80200000\n"
    stack = "stack_size 65536\n"
    for config in (
        origin,
        stack,
        stack + "image_base 0x80200001\n",
        origin + "stack_size 23\n",
        origin + stack + origin,
        origin + stack + stack,
        origin + "stack_size 0x10000000000000000\n",
    ):
        manifest.write_text("module invalid\n" + config, encoding="utf-8")
        expect_status([compiler, "check", "-target", "freestanding-riscv64", entry], 1)
    manifest.write_text("module valid\nimage_base 0\n" + stack, encoding="utf-8")
    run([compiler, "build", "-target", "freestanding-riscv64", "-o", folder / "zero", entry])
    expect_status([compiler, "check", "-target", "linux-riscv64", entry], 1)


def verify_address_space(compiler, folder, linked_program):
    """Move the same ARM64 program across the sign bit and to the last page."""
    source = folder / "high"
    source.mkdir(exist_ok=True)
    (source / "main.atl").write_text("@pure func main() int32 => 0\n", encoding="utf-8")

    def configure(origin):
        (source / "atl.mod").write_text(
            f"module high\nimage_base {origin:#x}\nstack_size 65536\n", encoding="utf-8",
        )

    def link(origin):
        configure(origin)
        binary = linked_program(compiler, folder, "freestanding-arm64", source, "release")
        data = binary.read_bytes()
        entry, table = struct.unpack_from("<QQ", data, 24)
        stride, count = struct.unpack_from("<HH", data, 54)
        code = None
        limit = 0
        for i in range(count):
            kind, flags, offset, address, physical, size, memory, _ = struct.unpack_from(
                "<II6Q", data, table + i * stride,
            )
            if kind != 1:
                continue
            if address != origin + offset or physical != address or address + memory > 1 << 64:
                raise RuntimeError(f"Invalid ELF load range at {address:#x} for origin {origin:#x}")
            limit = max(limit, offset + memory)
            if flags & 1 and address <= entry < address + size:
                code = data[offset:offset + size]
        if not code:
            raise RuntimeError(f"Entry {entry:#x} outside executable code")
        return code, entry - origin, limit

    reference = link(0)
    # Shifting the entire load image by a page-aligned bias leaves all
    # PC-relative instructions in this program unchanged.
    top = ((1 << 64) - reference[2]) & -4096
    for origin in ((1 << 63) - 8192, top):
        if link(origin) != reference:
            raise RuntimeError(f"PC-relative code changed at image base {origin:#x}")
    for origin in (top + 4096, (1 << 64) - 4096):
        configure(origin)
        expect_status([compiler, "build", "-release", "-target", "freestanding-arm64",
                       "-o", folder / "overflow", source], 1)


def verify(compiler, directory, linked_program):
    folder = directory / "firmware"
    folder.mkdir(exist_ok=True)
    for arch, machine in BOARDS.items():
        target = "freestanding-" + arch
        for mode in ("release", "debug"):
            image = linked_program(compiler, folder, target, SOURCE, mode)
            executed = boot(machine, image)
        action = "link and boot" if executed else "link only"
        print(f"Verified {target} {action} with standard library source")
    reject_invalid_settings(compiler, folder)
    verify_address_space(compiler, folder, linked_program)

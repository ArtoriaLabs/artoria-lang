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
    entry.write_text("func main() int32 {\n\treturn 0\n}\n", encoding="utf-8")
    manifest = folder / "atl.mod"
    origin = "image_base 0x80200000\n"
    stack = "stack_size 65536\n"
    for config in (
        origin + stack,
        "no_std\n" + origin,
        "no_std\n" + stack,
        "no_std\n" + stack + "image_base 0x80200001\n",
        "no_std\n" + origin + "stack_size 23\n",
        "no_std\n" + origin + stack + origin,
        "no_std\n" + origin + stack + stack,
        "no_std\n" + origin + "stack_size 0x10000000000000000\n",
    ):
        manifest.write_text("module invalid\n" + config, encoding="utf-8")
        expect_status([compiler, "check", "-target", "freestanding-riscv64", entry], 1)
    manifest.write_text("module valid\nno_std\nimage_base 0\n" + stack, encoding="utf-8")
    run([compiler, "build", "-target", "freestanding-riscv64", "-o", folder / "zero", entry])
    expect_status([compiler, "check", "-target", "linux-riscv64", entry], 1)


def verify(compiler, directory, linked_program):
    folder = directory / "firmware"
    folder.mkdir(exist_ok=True)
    tool = folder / compiler.name
    shutil.copy2(compiler, tool)
    for arch, machine in BOARDS.items():
        target = "freestanding-" + arch
        for mode in ("release", "debug"):
            image = linked_program(tool, folder, target, SOURCE, mode)
            executed = boot(machine, image)
        action = "link and boot" if executed else "link only"
        print(f"Verified {target} {action} without an SDK")
    reject_invalid_settings(tool, folder)

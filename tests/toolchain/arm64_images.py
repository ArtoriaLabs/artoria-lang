# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT


"""Check ARM64 desktop layouts and execute the self-contained ATL fixtures on QEMU."""

import hashlib
import struct

from native import expect_status


def process_exit_slot(segments, imports):
    """The loader may bind exactly one service for a standalone PE."""
    rva, _, table = segments[b".idata"]
    first = imports - rva
    lookup, name, address = struct.unpack_from("<I8xII", table, first)
    if table[first + 20:first + 40] != bytes(20):
        raise ValueError("Unexpected second DLL in standalone PE")
    hint, end = struct.unpack_from("<QQ", table, lookup - rva)
    library = table[name - rva:].split(b"\0", 1)[0]
    function = table[hint - rva + 2:].split(b"\0", 1)[0]
    if library.lower() != b"kernel32.dll" or function != b"ExitProcess" or end:
        raise ValueError("Expected only kernel32!ExitProcess in standalone PE")
    if struct.unpack_from("<QQ", table, address - rva) != (hint, 0):
        raise ValueError("Inconsistent PE import address table")
    return address


def pe(image, hosted):
    header, = struct.unpack_from("<I", image, 60)
    magic, machine, count = struct.unpack_from("<4sHH", image, header)
    if magic != b"PE\0\0" or machine != 0xAA64:
        raise ValueError("Expected an ARM64 PE file")
    optional = header + 24
    entry, base = struct.unpack_from("<I4xQ", image, optional + 16)
    imports, = struct.unpack_from("<I", image, optional + 120)
    exceptions = struct.unpack_from("<II", image, optional + 136)
    if not imports:
        raise ValueError("Missing PE import table")
    segments = {}
    for index in range(count):
        offset = optional + 240 + index * 40
        name, size, rva, stored, start = struct.unpack_from("<8sIIII", image, offset)
        segments[name.rstrip(b"\0")] = rva, size, image[start:start + min(stored, size)]

    begin, length, _ = segments[b".text"]
    table, size, procedures = segments[b".pdata"]
    unwind, _, records = segments[b".xdata"]
    if exceptions != (table, size) or not begin <= entry < begin + length:
        raise ValueError("Invalid PE entry or exception directory")
    previous = begin
    for function, info in struct.iter_unpack("<II", procedures):
        if not previous <= function < begin + length or info < unwind or info % 4:
            raise ValueError("Invalid ARM64 procedure range or unwind record")
        flags, = struct.unpack_from("<I", records, info - unwind)
        words = flags & 0x3FFFF
        previous = function + 4 * words
        if not words or previous > begin + length:
            raise ValueError("ARM64 unwind range exceeds code section")

    slot = None if hosted else base + process_exit_slot(segments, imports)
    regions = [(base + rva, size, data) for rva, size, data in segments.values()]
    return base + entry, regions, slot


def verify_signature(image, start, size, text_size):
    magic, length, count, slot, offset = struct.unpack_from(">5I", image, start)
    if (magic, length, count, slot) != (0xFADE0CC0, size, 1, 0) or start + size != len(image):
        raise ValueError("Invalid ad hoc signature container")
    directory = start + offset
    magic, length, version, flags, hashes, _, _, pages, limit = struct.unpack_from(">9I", image, directory)
    if (magic, length, version) != (0xFADE0C02, size - offset, 0x20400) or not flags & 2:
        raise ValueError("Invalid ad hoc code directory")
    if struct.unpack_from(">3Q", image, directory + 64) != (0, text_size, 1):
        raise ValueError("Incorrect signed executable range")
    stride, algorithm, _, exponent = struct.unpack_from(">4B", image, directory + 36)
    chunk = 1 << exponent
    if (stride, algorithm, limit, pages) != (32, 2, start, (start + chunk - 1) // chunk):
        raise ValueError("Invalid SHA-256 page table")
    expected = b"".join(hashlib.sha256(image[i:min(i + chunk, start)]).digest()
                        for i in range(0, start, chunk))
    if expected != image[directory + hashes:]:
        raise ValueError("Image changed after signing")


def macho(image, hosted):
    magic, cpu, _, kind, count, length = struct.unpack_from("<6I", image)
    if (magic, cpu, kind) != (0xFEEDFACF, 0x0100000C, 2):
        raise ValueError("Expected an ARM64 Mach-O executable")
    position = 32
    segments = {}
    entry = signature = bindings = None
    for _ in range(count):
        command, size = struct.unpack_from("<II", image, position)
        data = position + 8
        if command == 0x19:
            name, address, memory, start, stored = struct.unpack_from("<16s4Q", image, data)
            if (address | memory | start) % 16384 or memory < stored:
                raise ValueError("Invalid macOS ARM64 segment alignment")
            if address and memory:
                segments[name.rstrip(b"\0")] = address, memory, image[start:start + stored]
        elif command == 0x80000028:
            entry, = struct.unpack_from("<Q", image, data)
        elif command == 0x80000022:
            bindings, = struct.unpack_from("<I", image, data + 12)
        elif command == 0x1D:
            signature = struct.unpack_from("<II", image, data)
        position += size
    if position != 32 + length or bool(bindings) != hosted or not signature:
        raise ValueError("Incorrect Mach-O load commands")
    base, text_size, _ = segments[b"__TEXT"]
    if not entry or entry >= text_size:
        raise ValueError("Incorrect LC_MAIN entry offset")
    verify_signature(image, *signature, text_size)
    return base + entry, list(segments.values()), None


def execute_fixture(runner, path, entry, regions, exit_slot, expected):
    """Preserve linked addresses and instructions. Supply only process entry and exit."""
    page = 4096
    header = struct.Struct("<16sHHI3QI6H")
    segment = struct.Struct("<II6Q")
    launcher = struct.Struct("<III")
    # Each debug section adds another program header. Place instructions
    # after the entire table, including the launcher's own segment.
    count = len(regions) + 1
    start = header.size + count * segment.size
    size = (start + launcher.size + page - 1) & -page
    origin = min(address for address, _, _ in regions) - size
    program = bytearray(size)
    ident = b"\x7fELF\x02\x01\x01"
    launch_pc = origin + start
    header.pack_into(program, 0, ident, 2, 183, 1, launch_pc, header.size, 0, 0,
                     header.size, segment.size, count, 0, 0, 0)
    segment.pack_into(program, header.size, 1, 5, 0, origin, origin, size, size, page)
    # Mach-O returns to the launcher. Windows must call ExitProcess
    # through its IAT. Both pass the process status in w0 to exit_group.
    opcode = 0x94000000 if exit_slot is None else 0x14000000  # bl / b
    branch = opcode | ((entry - launch_pc) // 4)
    launcher.pack_into(program, start, branch, 0xD2800BC8, 0xD4000001)
    for index, (address, size, content) in enumerate(regions, 1):
        program.extend(bytes(-len(program) % page))
        permissions = 5 if address <= entry < address + size else 6
        segment.pack_into(program, header.size + index * segment.size, 1, permissions,
                          len(program), address, address, len(content), size, page)
        file_offset = len(program)
        program.extend(content)
        if exit_slot is not None and address <= exit_slot < address + size:
            struct.pack_into("<Q", program, file_offset + exit_slot - address, launch_pc + 4)
    wrapper = path.with_suffix(".elf")
    wrapper.write_bytes(program)
    wrapper.chmod(0o755)
    expect_status([*runner, wrapper], expected)

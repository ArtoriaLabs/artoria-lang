# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Interoperability with Python's standard library and protoc."""

import base64
import json
import random
import shutil
import struct
import subprocess
import sys
from pathlib import Path

FIXTURES = Path(__file__).resolve().parent / "fixtures" / "encoding"


def protoc(operation: str, payload: bytes) -> bytes:
    return subprocess.run(
        ["protoc", f"--{operation}=Packet", "packet.proto"],
        cwd=FIXTURES,
        input=payload,
        stdout=subprocess.PIPE,
        check=True,
    ).stdout


def frame(data: bytes) -> bytes:
    return struct.pack("<I", len(data)) + data


def packed_reading(row: dict) -> bytes:
    samples = row["samples"]
    point = row["point"]
    position = b"\0" if point is None else b"\1" + frame(struct.pack("<hh", point["x"], point["y"]))
    return b"".join((
        struct.pack("<Q", row["id"]),
        frame(row["label"].encode()),
        struct.pack(f"<I{len(samples)}i", len(samples), *samples),
        frame(base64.b64decode(row["payload"])),
        position,
        struct.pack("<d?", row["ratio"], row["active"]),
    ))


def exchange(compiler: Path, work: Path) -> None:
    program = work / ("exchange.exe" if sys.platform == "win32" else "exchange")
    subprocess.run([compiler, "build", "-o", program, FIXTURES / "exchange.atl"], check=True)
    rng = random.Random(123)
    rows = []
    for i in range(257):
        ratio = struct.unpack("<d", rng.randbytes(8))[0]
        if not (-sys.float_info.max <= ratio <= sys.float_info.max):
            ratio = 0.0
        rows.append({
            "active": bool(i % 2),
            "id": rng.getrandbits(64),
            "point": None if i % 3 else {"y": -32768 + i, "x": 32767},
            "label": str(i) + ' π🚀\n\0"\\',
            "ratio": ratio,
            "payload": base64.b64encode(rng.randbytes(i)).decode(),
            "samples": [rng.randint(-(2**31), 2**31 - 1) for _ in range(i % 32)],
        })
    source = work / "readings.json"
    packed = work / "readings.bin"
    reference = work / "reference.bin"
    decoded = work / "decoded.json"
    source.write_text(json.dumps(rows), encoding="utf8")
    reference.write_bytes(struct.pack("<I", len(rows)) + b"".join(
        b"\1" + frame(packed_reading(row)) for row in rows
    ))
    subprocess.run([program, source, packed, reference, decoded], check=True, timeout=30)
    if packed.read_bytes() != reference.read_bytes():
        raise RuntimeError("JSON to ordered binary disagrees with struct.pack")
    actual = json.loads(decoded.read_bytes())
    if actual != rows:
        raise RuntimeError("ordered binary to JSON disagrees with Python")
    print("Verified JSON and ordered binary interchange with Python")


def verify(compiler: Path, work: Path) -> None:
    exchange(compiler, work)
    if not shutil.which("protoc"):
        print("protoc unavailable, skipping the external protobuf comparison")
        return
    program = work / ("wire.exe" if sys.platform == "win32" else "wire")
    subprocess.run(
        [compiler, "build", "-o", program, FIXTURES / "protobuf.atl"], check=True
    )
    cases = [
        'id: 150 numbers: [3, 270, 86942] index: 0',
        r"""
        id: -2147483648
        delta: -9223372036854775808
        item { id: 18446744073709551615 text: "utf8 \u20ac \U0001f602" }
        numbers: [0, 1, -1, 2147483647]
        checksum: 4294967295
        offset: -8383838383838383
        labels { key: "a" value: 0 }
        labels { key: "x" value: -42 }
        name: ""
        data: "\000\377\042"
        rate: 3.141592653589793
        samples: [-1.25, 0, 2.5]
        state: BUSY
        flags: [false, true, true]
        signed: [-2147483648, 2147483647, -1, 1]
        children { id: 42 text: "hello" }
        children {}
        catalog { key: -7 value { id: 100 text: "nested" } }
        catalog { key: 0 value {} }
        """,
        'children { text: "' + "x" * 20000 + '" }',
        "numbers: [" + ", ".join(str(i) for i in range(8192)) + "]",
    ]
    incoming = work / "input.pb"
    outgoing = work / "output.pb"
    for text in cases:
        wire = protoc("encode", text.encode())
        incoming.write_bytes(wire)
        subprocess.run([program, incoming, outgoing], check=True, timeout=30)
        if protoc("decode", wire) != protoc("decode", outgoing.read_bytes()):
            raise RuntimeError(f"protobuf mismatch in {outgoing}")
    print("Verified ATL packet exchange with protoc")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

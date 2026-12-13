"""Interoperability with an independent protobuf implementation."""

import shutil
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


def verify(compiler: Path, work: Path) -> None:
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

# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Exchange compressed streams in both directions with independent implementations."""

import gzip
import random
import sys
import tempfile
import zlib
from pathlib import Path

from native import run

FIXTURES = Path(__file__).resolve().parent / "fixtures" / "compression"


def corpus():
    rng = random.Random(530)
    yield b"", 1, "balanced"
    yield b"\x00\xff\x00", 2, "fast"
    yield b"abcde" * 15000, 1, "best"
    yield bytes(range(256)) * 259, 17, "literals"
    yield rng.randbytes(65535), 8192, "store"
    yield rng.randbytes(131073), 4096, "balanced"
    phrases = [rng.randbytes(rng.randrange(8, 300)) for _ in range(100)]
    yield b"".join(rng.choices(phrases, k=3000)), 257, "dense"
    yield (b"abcde" * 9000 + rng.randbytes(3000)) * 14, 65536, "fast"


def exchange(program, folder, codec, plain, compressed, chunk, level, dictionary=b""):
    files = [folder / name for name in ("plain", "encoded", "dictionary", "output")]
    for path, data in zip(files, (plain, compressed, dictionary)):
        path.write_bytes(data)
    files[-1].unlink(missing_ok=True)
    run([program, codec, str(chunk), level, *files], timeout=30)
    return files[-1].read_bytes()


def verify_deflate(program, folder):
    for i, (plain, chunk, level) in enumerate(corpus()):
        dictionary = plain[-40000:] if i == 6 else b""
        strategy = zlib.Z_FIXED if i == 3 else zlib.Z_DEFAULT_STRATEGY
        for codec, window in (("deflate", -15), ("zlib", 15)):
            enc = zlib.compressobj(i % 10, wbits=window, strategy=strategy, zdict=dictionary)
            encoded = enc.compress(plain) + enc.flush()
            result = exchange(program, folder, codec, plain, encoded, chunk, level, dictionary)
            dec = zlib.decompressobj(wbits=window, zdict=dictionary)
            if dec.decompress(result) != plain or not dec.eof or dec.unused_data:
                raise ValueError(f"{codec} {level} failed with {len(plain)} bytes")
            if i in (2, 6, 7) and len(result) >= len(plain) // 2:
                raise ValueError(f"{codec} {level} failed to compress repeated data")
        cut = len(plain) // 3
        members = gzip.compress(plain[:cut]) + gzip.compress(plain[cut:])
        result = exchange(program, folder, "gzip", plain, members, chunk, level)
        if gzip.decompress(result) != plain or zlib.decompress(result, wbits=31) != plain:
            raise ValueError(f"gzip {level} failed with {len(plain)} bytes")
    print("Verified DEFLATE, zlib, gzip, preset history and concatenated members")


def verify_zstd(program, folder):
    try:
        from compression import zstd
    except ImportError:
        print("Python compression.zstd unavailable, skipping independent Zstandard exchange")
        return
    samples = [
        f'{{"name":"asset-{i}", "vertices":{i * 7}, "region":"sector-{i % 19}"}}'.encode()
        for i in range(4096)
    ]
    records = b"\n".join(samples)
    dictionaries = [
        zstd.ZstdDict(records[:16384], is_raw=True),
        zstd.train_dict(samples[:1024], 4096),
    ]
    settings = zstd.CompressionParameter
    jobs = [(data, chunk, level, None) for data, chunk, level in corpus()]
    jobs.extend((records, 131, "balanced", d) for d in dictionaries)
    jobs.append((records, 4096, "best", None))
    for i, (data, chunk, level, dictionary) in enumerate(jobs):
        options = {
            settings.compression_level: (1, 6, 13)[i % 3],
            settings.checksum_flag: int(i % 3 != 0),
            settings.content_size_flag: i % 2,
        }
        encoded = zstd.compress(data, options=options, zstd_dict=dictionary)
        prefix = dictionary.dict_content if dictionary else b""
        result = exchange(program, folder, "zstd", data, encoded, chunk, level, prefix)
        if zstd.decompress(result, zstd_dict=dictionary) != data:
            raise ValueError(f"Zstandard {level} failed with {len(data)} bytes")
        if data == records and len(result) > len(records) // 2:
            raise ValueError("Expected Zstandard to compress repeated records")
    print("Verified Zstandard frames, checksums, raw and trained dictionaries")


def verify(compiler, work):
    program = work / ("codec.exe" if sys.platform == "win32" else "codec")
    run([compiler, "build", "-O2", "-verify-ir", "-o", program, FIXTURES / "codec.atl"])
    with tempfile.TemporaryDirectory(dir=work) as tmp:
        verify_deflate(program, Path(tmp))
        verify_zstd(program, Path(tmp))


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

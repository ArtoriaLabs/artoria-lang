# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Exchange SQLite files, writer locks and unfinished transactions."""

import sqlite3
import subprocess
import sys
import tempfile
from contextlib import closing
from pathlib import Path

from native import run

FIXTURE = Path(__file__).resolve().parent / "fixtures/database/interop.atl"


def interrupt_writer(path: Path) -> None:
    # A cache spill forces a native SQLite writer to sync real journal
    # records before the process exits without invoking its cleanup code.
    subprocess.run(
        [sys.executable, "-c", """
import os
import sqlite3
import sys
db = sqlite3.connect(sys.argv[1])
db.execute("PRAGMA cache_size=6")
db.execute("BEGIN IMMEDIATE")
db.execute("UPDATE packets SET payload=zeroblob(3000)")
os._exit(0)
""", path],
        check=True, timeout=30,
    )
    journal = path.with_name(path.name + "-journal")
    with journal.open("rb") as source:
        if source.read(8) != bytes.fromhex("d9d505f920a163d7"):
            raise RuntimeError("SQLite did not spill any journaled pages")


def check(db: sqlite3.Connection, expected: list) -> None:
    state = db.execute("PRAGMA integrity_check").fetchall()
    if state != [("ok",)]:
        raise RuntimeError(f"SQLite integrity check failed {state[:3]}")
    if db.execute("SELECT * FROM packets ORDER BY id").fetchall() != expected:
        raise RuntimeError("SQLite round-trip changed records")


def check_output(program: Path, path: Path, action: str, rows: list) -> None:
    result = run([program, path, action], capture=True)
    expected = (len(rows), rows[0][0], rows[-1][0], sum(len(row[2]) for row in rows))
    if tuple(map(int, result.stdout.split())) != expected:
        raise RuntimeError(f"Unexpected ATL database snapshot {result.stdout!r}")


def exchange(program: Path, path: Path, page_size: int, encoding: str) -> None:
    rows = [(i, f"π東京{i}", bytes([i]) * (i * 13)) for i in range(1, 180)]
    with closing(sqlite3.connect(path)) as db:
        db.execute(f"PRAGMA page_size={page_size}")
        db.execute(f"PRAGMA encoding='{encoding}'")
        db.execute("CREATE TABLE packets(id INTEGER PRIMARY KEY, label TEXT UNIQUE, payload BLOB)")
        db.execute("CREATE INDEX by_size ON packets(length(payload))")
        db.executemany("INSERT INTO packets VALUES(?,?,?)", rows)
        db.commit()

        db.execute("BEGIN IMMEDIATE")
        db.execute("UPDATE packets SET label='not visible' WHERE id=1")
        check_output(program, path, "busy", rows)
        db.rollback()
        db.execute("BEGIN")
        check(db, rows)
        check_output(program, path, "busy", rows)
        db.rollback()
        check(db, rows)

    if page_size == 512:
        interrupt_writer(path)
        check_output(program, path, "read", rows)
        with closing(sqlite3.connect(path)) as db:
            check(db, rows)
    run([program, path, "interrupt"])
    with closing(sqlite3.connect(path)) as db:
        check(db, rows)

    check_output(program, path, "write", rows)
    expected = [(i, label + "-new", data) for i, label, data in rows if i % 2]
    expected.append((9000, "🚀", b"\x00\xff"))
    with closing(sqlite3.connect(path)) as db:
        check(db, expected)


def wal_exchange(program: Path, path: Path, page_size: int) -> None:
    # Cross a shared index block boundary on the smallest page size.
    length = 22000 if page_size == 512 else 33
    rows = [(i, f"row-{i}", bytes([i]) * length) for i in range(1, 101)]
    with closing(sqlite3.connect(path, timeout=0)) as db:
        db.execute(f"PRAGMA page_size={page_size}")
        assert db.execute("PRAGMA journal_mode=WAL").fetchone() == ("wal",)
        db.execute("PRAGMA wal_autocheckpoint=0")
        db.execute("CREATE TABLE packets(id INTEGER PRIMARY KEY, label TEXT UNIQUE, payload BLOB)")
        db.execute("CREATE INDEX by_size ON packets(length(payload))")
        db.executemany("INSERT INTO packets VALUES(?,?,?)", rows)
        db.commit()
        db.execute("BEGIN IMMEDIATE")
        db.execute("UPDATE packets SET label='invisible' WHERE id=1")
        check_output(program, path, "busy", rows)
        db.rollback()
        db.execute("BEGIN")
        check(db, rows)
        check_output(program, path, "write", rows)
        expected = [(i, label + "-new", data) for i, label, data in rows if i % 2]
        expected.append((9000, "🚀", b"\x00\xff"))
        check_output(program, path, "partial", expected)
        check(db, rows)
        db.rollback()
        check(db, expected)
        db.execute("INSERT INTO packets VALUES (9999,'followup',x'01')")
        db.commit()
        expected.append((9999, "followup", b"\x01"))
        check_output(program, path, "read", expected)
        check_output(program, path, "truncate", expected)
        assert path.with_name(path.name + "-wal").stat().st_size == 0
        check(db, expected)
        assert db.execute("PRAGMA wal_checkpoint(TRUNCATE)").fetchone() == (0, 0, 0)
        check_output(program, path, "read", expected)
    with closing(sqlite3.connect(path)) as reopened:
        check(reopened, expected)


def wal_recovery(program: Path, path: Path) -> None:
    subprocess.run(
        [sys.executable, "-c", """
import os
import sqlite3
import sys
db = sqlite3.connect(sys.argv[1])
db.execute("PRAGMA page_size=512")
db.execute("PRAGMA journal_mode=WAL")
db.execute("PRAGMA wal_autocheckpoint=0")
db.execute("PRAGMA cache_size=6")
db.execute("CREATE TABLE packets(id INTEGER PRIMARY KEY, label TEXT, payload BLOB)")
db.execute("INSERT INTO packets VALUES(1,'committed',zeroblob(10))")
db.commit()
db.execute("UPDATE packets SET payload=zeroblob(65536)")
os._exit(0)
""", path],
        check=True, timeout=30,
    )
    wal = path.with_name(path.name + "-wal")
    assert wal.stat().st_size > 32768
    with wal.open("r+b") as stream:
        stream.truncate(wal.stat().st_size - 83)
    rows = [(1, "committed", bytes(10))]
    check_output(program, path, "read", rows)
    check_output(program, path, "write", rows)
    with closing(sqlite3.connect(path)) as db:
        check(db, [(1, "committed-new", bytes(10)), (9000, "🚀", b"\x00\xff")])


def verify(compiler: Path, work: Path) -> None:
    program = work / ("database.exe" if sys.platform == "win32" else "database")
    run([compiler, "build", "-verify-ir", "-O2", "-o", program, FIXTURE])
    with tempfile.TemporaryDirectory(dir=work) as folder:
        root = Path(folder)
        wal_recovery(program, root / "unfinished.db")
        path = root / "created.db"
        run([program, path, "create"])
        with closing(sqlite3.connect(path)) as db:
            check(db, [(-8, "東京", b"\x00\xff")])
        for page_size, encoding in [(512, "UTF-8"), (4096, "UTF-16le"), (65536, "UTF-16be")]:
            exchange(program, root / f"ページ-{page_size}.db", page_size, encoding)
            wal_exchange(program, root / f"wal-{page_size}.db", page_size)
    print(f"Verified file exchange, WAL snapshots, locking and hot journals with SQLite {sqlite3.sqlite_version}")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

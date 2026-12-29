# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Exchange SQLite files, writer locks and unfinished transactions."""

import json
import os
import random
import sqlite3
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing, contextmanager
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


def indexed_edits(program: Path, path: Path, without_rowid: bool) -> None:
    """Use the same mixed write workload on a file from each engine."""
    suffix = " WITHOUT ROWID" if without_rowid else ""
    statements = [
        "BEGIN",
        "CREATE TABLE edits(id INTEGER PRIMARY KEY, name TEXT COLLATE NOCASE UNIQUE, "
        "v INTEGER, body BLOB, doubled INTEGER AS (v*2) STORED)" + suffix,
        "CREATE INDEX ordered ON edits(v DESC,name)",
        "CREATE INDEX filtered ON edits(lower(name),v) WHERE v>4",
        "CREATE UNIQUE INDEX negative ON edits(doubled) WHERE v<0",
    ]
    for i in range(260):
        key = i * 113 % 263
        statements.append(f"INSERT INTO edits VALUES({key},'A{key}',{key % 49},zeroblob({key * 32 % 1340}))")
    rng = random.Random(521)
    for _ in range(650):
        key, target, size = (rng.randrange(340) for _ in range(3))
        name = f"B{target % 113}"
        value = size % 64 - 7
        statements.append(rng.choice([
            f"REPLACE INTO edits VALUES({key},'{name}',{value},zeroblob({size}))",
            f"DELETE FROM edits WHERE name=lower('{name}')",
            f"UPDATE OR REPLACE edits SET name='{name}',v={value} WHERE id={key}",
            f"UPDATE OR IGNORE edits SET id={key},body=zeroblob({size}) WHERE id={target}",
            f"INSERT INTO edits VALUES({key},'{name}',{value},zeroblob(1)) "
            "ON CONFLICT DO UPDATE SET body=excluded.body",
        ]))
    statements.append("COMMIT")
    script = ";\n".join(statements) + ";"
    with closing(sqlite3.connect(path)) as db:
        db.executescript("PRAGMA page_size=512; PRAGMA user_version=1")
    source = path.with_suffix(".sql")
    source.write_text(script, encoding="utf-8")
    run([program, path, "script", source])
    with closing(sqlite3.connect(":memory:")) as expected, closing(sqlite3.connect(path)) as actual:
        expected.executescript(script)
        assert actual.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
        for query in ("SELECT * FROM edits ORDER BY id", "PRAGMA index_list(edits)"):
            assert actual.execute(query).fetchall() == expected.execute(query).fetchall()


def bulk_transfer(program: Path, root: Path) -> None:
    """Copy interior cells and overflow payloads across page sizes and within one pager."""
    source = root / "original.db"
    target = root / "copies.db"
    secondary = "CREATE INDEX by_name ON {}(lower({}) DESC, length({})) WHERE {}%3=0"
    folders = ("CREATE TABLE folders(name TEXT COLLATE NOCASE, revision INT, body BLOB, "
               "PRIMARY KEY(name,revision DESC)) WITHOUT ROWID")
    with closing(sqlite3.connect(source)) as db:
        db.execute("PRAGMA page_size=512")
        db.execute("CREATE TABLE original(k INTEGER PRIMARY KEY,label TEXT,body BLOB,"
                   "n INT AS (length(body)) STORED CHECK(n>=0))")
        db.execute(secondary.format("original", "label", "body", "k"))
        db.execute(folders)
        db.executemany("INSERT INTO original VALUES(?,?,?)", [
            (7 * i, f"備忘-{i % 40}", bytes([i % 256]) * (i * 67 % 6200)) for i in range(1, 901)
        ])
        db.execute("INSERT INTO folders SELECT label,k,body FROM original")
        db.commit()
    with closing(sqlite3.connect(target)) as db:
        db.executescript("PRAGMA page_size=4096; PRAGMA auto_vacuum=FULL;")
        for name in ("messages", "mirror"):
            db.execute(f"CREATE TABLE {name}(id INTEGER PRIMARY KEY AUTOINCREMENT,title TEXT,data BLOB,"
                       "size INT AS (length(data)) STORED CHECK(size>=0))")
            db.execute(secondary.replace("by_name", "by_" + name).format(name, "title", "data", "id"))
        db.execute(folders)
    run([program, target, "copy", source])
    with closing(sqlite3.connect(source)) as original, closing(sqlite3.connect(target)) as copy:
        assert copy.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
        expected = original.execute("SELECT * FROM original ORDER BY k").fetchall()
        for name in ("messages", "mirror"):
            assert copy.execute(f"SELECT * FROM {name} ORDER BY id").fetchall() == expected
            assert copy.execute("SELECT seq FROM sqlite_sequence WHERE name=?", (name,)).fetchone() == (6300,)
        ordered = "SELECT * FROM folders ORDER BY name, revision"
        assert copy.execute(ordered).fetchall() == original.execute(ordered).fetchall()


def json_exchange(program: Path, path: Path) -> None:
    """Read native JSONB in ATL and validate every edited tree in SQLite."""
    docs = [
        (i, json.dumps({"id": i, "data": ["海", None, "x" * n], "opts": {"keep": True}}))
        for i, n in enumerate((0, 11, 12, 255, 256, 65535, 65536))
    ]
    script = """
        BEGIN;
        UPDATE docs SET body=jsonb_set(body,'$.data[#]',id,'$.opts.extra',json('[1,2]'));
        UPDATE docs SET body=jsonb_patch(body,'{"opts":{"keep":null,"ready":true}}');
        CREATE TABLE leaves(doc INTEGER, path TEXT, item);
        INSERT INTO leaves SELECT d.id, j.fullkey, j.atom FROM docs d, json_tree(d.body) j
            WHERE j.atom IS NOT NULL;
        COMMIT;
    """
    with closing(sqlite3.connect(path)) as db, closing(sqlite3.connect(":memory:")) as expected:
        for conn in (db, expected):
            conn.execute("CREATE TABLE docs(id INTEGER PRIMARY KEY, body BLOB)")
            conn.executemany("INSERT INTO docs VALUES(?, jsonb(?))", docs)
            conn.commit()
        expected.executescript(script)
        source = path.with_suffix(".sql")
        source.write_text(script, encoding="utf-8")
        run([program, path, "script", source])
        assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
        for sql in (
            "SELECT id, json_valid(body,8), json(body) FROM docs ORDER BY id",
            "SELECT * FROM leaves ORDER BY doc,path",
        ):
            assert db.execute(sql).fetchall() == expected.execute(sql).fetchall()


def vacuum_exchange(program: Path, path: Path, journal: str) -> None:
    copy = path.with_suffix(".copy")
    rows = [(i, f"海-{i}", bytes([i]) * (310 * (i % 7))) for i in range(230)]
    with closing(sqlite3.connect(path)) as db:
        db.executescript(f"""
            PRAGMA page_size=512;
            PRAGMA encoding='UTF-16be';
            PRAGMA auto_vacuum=INCREMENTAL;
            PRAGMA journal_mode={journal};
            CREATE TABLE sample(id INTEGER, label TEXT, body BLOB, PRIMARY KEY(id,label)) WITHOUT ROWID;
            CREATE INDEX bodies ON sample(body);
        """)
        db.executemany("INSERT INTO sample VALUES(?,?,?)", rows)
        db.commit()
    run([program, path, "rebuild", copy])
    expected = [row for row in rows if row[0] % 3]
    for result in (path, copy):
        with closing(sqlite3.connect(result)) as db:
            width = 512 if result == path and journal == "WAL" else 4096
            assert db.execute("PRAGMA page_size").fetchone() == (width,)
            assert db.execute("PRAGMA auto_vacuum").fetchone() == (1,)
            assert db.execute("PRAGMA freelist_count").fetchone() == (0,)
            assert db.execute("SELECT * FROM sample ORDER BY id").fetchall() == expected
            db.execute("DELETE FROM sample WHERE id > 90")
            db.commit()
            assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]


@contextmanager
def journal_directory(work: Path):
    # A child journal stores the absolute super-journal path. Give Linux
    # SQLite and the isolated Darwin process the same name for this folder.
    if os.environ.get("ATL_DARLING") != "1":
        yield work.resolve()
        return
    with tempfile.TemporaryDirectory(dir="/tmp", prefix="atl-journals-") as folder:
        shared = Path(folder)
        run(["/bin/ln", "-s", shared, folder])
        try:
            yield shared
        finally:
            run(["/bin/rm", folder])


def attached_exchange(program: Path, root: Path) -> None:
    source = root / "source-á.db"
    destination = root / "移動.db"
    rows = [(n, f"record-{n}", bytes([n]) * (n * 51)) for n in range(1, 50)]
    for file, width in ((source, 512), (destination, 4096)):
        with closing(sqlite3.connect(file, isolation_level=None)) as db:
            db.executescript(f"""
                PRAGMA page_size={width};
                PRAGMA user_version=9;
                CREATE TABLE packets(id INTEGER PRIMARY KEY, label TEXT UNIQUE, payload BLOB);
            """)
            if file == source:
                db.executemany("INSERT INTO packets VALUES(?,?,?)", rows)

    with closing(sqlite3.connect(destination)) as reader:
        reader.execute("BEGIN")
        check(reader, [])
        run([program, source, "blocked", destination])
        with closing(sqlite3.connect(source)) as db:
            check(db, rows)
        check(reader, [])

    run([program, source, "transfer", destination])
    for file, expected in ((source, []), (destination, rows)):
        with closing(sqlite3.connect(file)) as db:
            check(db, expected)
    for action, version in (("before", 9), ("after", 81)):
        # Pass the shared spelling through native.run without path translation.
        run([program, str(source), action, str(destination)])
        trailer = source.with_name(source.name + "-journal").read_bytes()
        width = int.from_bytes(trailer[-16:-12], "big")
        coordinator = Path(trailer[-16 - width:-16].decode())
        assert coordinator.is_file() == (action == "before"), (action, coordinator)
        result = run([program, destination, "version"], capture=True)
        assert int(result.stdout) == version
        with closing(sqlite3.connect(source)) as db:
            recovered = db.execute("PRAGMA user_version").fetchone()
            assert recovered == (version,), (action, recovered, version)
            check(db, [])
        with closing(sqlite3.connect(destination)) as db:
            check(db, rows)


def contention(program: Path, root: Path, journal: str, action: str) -> None:
    path = root / f"{journal}-{action}.db"
    ready = path.with_suffix(".ready")
    with closing(sqlite3.connect(path, isolation_level=None)) as db, ThreadPoolExecutor(1) as pool:
        db.execute("PRAGMA journal_mode=" + journal)
        db.executescript("CREATE TABLE counter(n); INSERT INTO counter VALUES(1); BEGIN;")
        if action == "wait_write":
            db.execute("UPDATE counter SET n=10")
        else:
            assert db.execute("SELECT n FROM counter").fetchone() == (1,)
        request = pool.submit(run, [program, path, action, ready], timeout=20)
        while not ready.exists():
            if request.done():
                request.result()
                raise AssertionError("Expected a conflicting lock")
            time.sleep(0.01)
        # Commit after the contender has started its blocking attempt.
        time.sleep(0.06)
        db.commit()
        request.result()
        expected = 11 if action == "wait_write" else 2
        assert db.execute("SELECT n FROM counter").fetchall() == [(expected,)]
        assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]


def verify(compiler: Path, work: Path) -> None:
    program = work / ("database.exe" if sys.platform == "win32" else "database")
    run([compiler, "build", "-verify-ir", "-O2", "-o", program, FIXTURE])
    with tempfile.TemporaryDirectory(dir=work) as folder:
        root = Path(folder)
        bulk_transfer(program, root)
        for journal in ("delete", "wal"):
            contention(program, root, journal, "wait_write")
            contention(program, root, journal, "wait_commit" if journal == "delete" else "wait_checkpoint")
        with journal_directory(root) as shared:
            attached_exchange(program, shared)
        for journal in ("DELETE", "WAL"):
            vacuum_exchange(program, root / f"compact-{journal}.db", journal)
        if sqlite3.sqlite_version_info >= (3, 45, 0):
            json_exchange(program, root / "documents.db")
        indexed_edits(program, root / "edits.db", False)
        indexed_edits(program, root / "primary.db", True)
        wal_recovery(program, root / "unfinished.db")
        path = root / "created.db"
        run([program, path, "create"])
        with closing(sqlite3.connect(path)) as db:
            check(db, [(-8, "東京", b"\x00\xff")])
        for page_size, encoding in [(512, "UTF-8"), (4096, "UTF-16le"), (65536, "UTF-16be")]:
            exchange(program, root / f"ページ-{page_size}.db", page_size, encoding)
            wal_exchange(program, root / f"wal-{page_size}.db", page_size)
    print(f"Verified file exchange, attached commits, vacuum, integrity, WAL snapshots, locking and hot journals with SQLite {sqlite3.sqlite_version}")


if __name__ == "__main__":
    verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())

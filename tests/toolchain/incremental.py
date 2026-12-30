# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

"""Compare incremental and cold native builds across edits and checkouts."""
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory

from native import run


def write(file, source):
    file.parent.mkdir(parents=True, exist_ok=True)
    file.write_text(source, encoding="utf-8")


def build(compiler, source, cache, destination, *flags, hit=None, native=None, parsed=None):
    command = [compiler, "build", "-timings", "-cache", cache, *flags, "-o", destination, source]
    try:
        result = run(command, capture=True)
    except subprocess.CalledProcessError as error:
        raise AssertionError(error.stdout + error.stderr) from error
    log = result.stdout + result.stderr
    if hit is not None and (b"cache hit" in log) != hit:
        raise AssertionError(f"Expected cache hit={hit} for {source} {flags}, got {log!r}")
    if parsed is not None:
        reuse = re.search(rb"reused parsed files (\d+) of (\d+)\b", log)
        if not reuse or int(reuse[1]) < parsed:
            raise AssertionError(f"Expected at least {parsed} reused syntax trees for {source}, got {log!r}")
    if native is not None:
        reuse = re.search(rb"reused native functions (\d+) of (\d+)\b", log)
        if not reuse or tuple(map(int, reuse.groups())) != native:
            raise AssertionError(f"Expected native hits/total {native} for {source}, got {log!r}")
    return destination.read_bytes()


def exercise(compiler, root):
    original = root / "source"
    copy = root / "moved 计数"
    cache = root / "shared"
    first = original / "game"
    second = copy / "game"
    write(first / "atl.mod", "module game\nrequire ../engine\n")
    write(first / "main.atl", """from engine.core import score
func main() int32 {
	println(score())
	return 0
}
""")
    write(original / "engine/atl.mod", "module engine\n")
    write(original / "engine/core.atl", """@pure
func score() int32 => 42
""")
    shutil.copytree(original, copy)
    out = root / "game.exe"
    moved = root / "elsewhere/renamed.exe"
    expected = build(compiler, first, cache, out, hit=False)
    if build(compiler, second, cache, moved, hit=True) != expected:
        raise AssertionError("Relocating the checkout changed the release program")
    # Even same-length damage must not be used as an object or executable.
    artifact = next(p for p in cache.iterdir() if p.is_file() and p.suffix in ("", ".exe", ".o"))
    data = bytearray(artifact.read_bytes())
    data[len(data) // 2] ^= 1
    artifact.write_bytes(data)
    if build(compiler, second, cache, moved, hit=False) != expected:
        raise AssertionError("Damaged cache entry survived a rebuild")
    next(cache.glob("*.deps")).write_bytes(b"truncated")
    if build(compiler, first, cache, out, hit=False) != expected:
        raise AssertionError("Truncated dependency graph changed the result")

    build(compiler, first, cache, out, "-debug", hit=False)
    debug = build(compiler, second, cache, moved, "-debug", hit=False)
    if debug != build(compiler, second, root / "clean", out, "-debug"):
        raise AssertionError("Debug locations still refer to the previous checkout")
    build(compiler, first, cache, out, "-O2", hit=False)
    build(compiler, second, cache, moved, "-O2", hit=True)

    dependency = copy / "engine/core.atl"
    before = dependency.stat()
    write(dependency, dependency.read_text(encoding="utf-8").replace("42", "43"))
    os.utime(dependency, ns=(before.st_atime_ns, before.st_mtime_ns))
    edited = build(compiler, second, cache, moved, hit=False)
    if edited == expected or edited != build(compiler, second, root / "cold", out):
        raise AssertionError("A same-timestamp dependency edit used stale code")
    if b"43" not in run([moved], capture=True).stdout:
        raise AssertionError("Edited program did not use its own dependency")

    # Concurrent writers must leave a coherent entry even if their logical
    # project names coincide and their dependency contents differ.
    if os.environ.get("ATL_DARLING") != "1":
        def compile_copy(i):
            source = first if i % 2 == 0 else second
            image = build(compiler, source, root / "race", root / f"copy{i}.exe")
            if image != (expected if i % 2 == 0 else edited):
                raise AssertionError("Concurrent build mixed two project revisions")

        with ThreadPoolExecutor(max_workers=4) as pool:
            list(pool.map(compile_copy, range(8)))
        compile_copy(8)
        compile_copy(9)


def windows_replacement(compiler, root):
    source = root / "locked.atl"
    output = root / "locked.exe"
    cache = root / "publish"
    write(source, "@pure\nfunc main() {}\n")
    expected = build(compiler, source, cache, output, hit=False)
    write(source, "@pure\nfunc main() int32 => 7\n")
    # A Windows reader without FILE_SHARE_DELETE temporarily bars renames.
    # A lasting lock must preserve the previous executable and identify it.
    with output.open("rb") as reader:
        command = [compiler, "build", "-cache", cache, "-o", output, source]
        failure = subprocess.run(command, capture_output=True, timeout=10)
        if failure.returncode != 1 or output.name.encode() not in failure.stderr:
            raise AssertionError(f"Missing output diagnostic for a locked executable: {failure}")
        if reader.read() != expected:
            raise AssertionError("Failed replacement altered the old executable")

    with ThreadPoolExecutor(max_workers=1) as pool:
        with output.open("rb"):
            pending = pool.submit(build, compiler, source, cache, output, hit=True)
            try:
                pending.result(timeout=0.05)
            except TimeoutError:
                pass
        published = pending.result()
    if published != build(compiler, source, root / "fresh", root / "fresh.exe", hit=False):
        raise AssertionError("A temporary reader changed the published program")


def syntax_inputs(compiler, root):
    app = root / "rules"
    cache = root / "syntax-cache"
    out = root / "rules.exe"
    write(app / "atl.mod", "module rules\n")
    write(app / "score.atl", """#define SCALE(x) unchecked(x * RATE)

// Reusing the unbound tree must preserve which operands only read
// their values. The inner induction bounds depend on both endpoints.
@pure
func window(input int16) int64 {
	lo := int64(input)
	hi := lo + 3
	var result int64
	for _ in 0..2 {
		for index in lo..hi {
			result = index * hi + lo
		}
	}
	return result
}

@pure
func score(input int32) int32 {
#ifdef DOUBLE
	return unchecked(SCALE(input) + SCALE(input))
#else
	return SCALE(input)
#endif
}
""")
    # Reposition the imported file without changing its local macro or
    # the option arena. Change the option value without changing its size.
    for options in [("-D", "RATE=5"), ("-D", "DOUBLE", "-D", "RATE=7")]:
        for i in (1, 127):
            source = """from rules.score import score, window

@pure
func main() int32 => window(0) == 6 ? score(2) : int32(1)
"""
            write(app / "main.atl", "// " + "x" * i + "\n" + source)
            result = build(compiler, app, cache, out, *options, hit=False, parsed=1 if i == 127 else None)
            if result != reference(compiler, app, root, options):
                raise AssertionError("Cached macro expansion differs after relocating the source")

    for rate in (3, 9):
        write(app / "main.atl", f"#global_define RATE {rate}\n" + source)
        result = build(compiler, app, cache, out, hit=False)
        if result != reference(compiler, app, root, ()):
            raise AssertionError("A cached import used another entry's macro")

    # The query is in an unchanged import. Only the supplier changes.
    write(app / "atl.mod", "module rules\nprovide rules.clock from rules.board\n")
    write(app / "clock.atl", "@provided @pure\nfunc ticks() int32\n")
    write(app / "main.atl", "from rules.query import enabled\n\n@pure\nfunc main() int32 => enabled()\n")
    write(app / "query.atl", """@pure
func enabled() int32 {
#if provided(rules.clock.ticks)
	return 1
#else
	return 0
#endif
}
""")
    versions = []
    for name in ("other", "ticks", "other"):
        write(app / "board.atl", f"@pure\nfunc {name}() int32 => 4\n")
        result = build(compiler, app, cache, out)
        if result != reference(compiler, app, root, ()):
            raise AssertionError("The supplier changed but the cached query did not")
        versions.append(result)
    if versions[0] == versions[1] or versions[0] != versions[2]:
        raise AssertionError("Provider availability did not follow the selected implementation")


def add_requirements(compiler, root):
    app = root / "client"
    manifest = app / "src/atl.mod"
    manifest.parent.mkdir(parents=True)
    manifest.write_bytes(b"module client\r\n// dependencies\r\n")
    write(root / "model library/atl.mod", "module models\n")
    write(root / "model library/data.atl", "@pure\nfunc weight() int32 => 27\n")
    write(app / "src/main.atl", """from product.data import weight

func main() {
	println(weight())
}
""")
    run([compiler, "get", "-C", app, "../model library", "as", "product"], capture=True)
    expected = manifest.read_bytes()
    nested = app / "src/detail"
    nested.mkdir()
    run([compiler, "get", "-C", nested, "../../../model library"], capture=True)
    if manifest.read_bytes() != expected or expected.count(b"\n") != expected.count(b"\r\n"):
        raise AssertionError("atl get lost the alias, duplicated a dependency or changed line endings")
    binary = root / "consumer.exe"
    build(compiler, manifest.parent, root / "client-cache", binary)
    if run([binary], capture=True).stdout.strip() != b"27":
        raise AssertionError("Added dependency did not resolve from the application source")
    write(root / "duplicate/atl.mod", "module product\n")
    for invalid in ("../duplicate", "../missing"):
        try:
            run([compiler, "get", "-C", app, invalid], capture=True)
        except subprocess.CalledProcessError:
            if manifest.read_bytes() != expected:
                raise AssertionError("A failed get changed the working manifest")
        else:
            raise AssertionError(f"Accepted invalid dependency {invalid}")


def conditional_requirements(compiler, root):
    app = root / "application"
    local = root / "working copy"
    bundled = root / "bundled"
    cache = root / "module-selection"
    binary = root / "selection.exe"
    write(app / "atl.mod", """module application
#if MODULE_EXISTS("../working copy")
require "../working copy" as lib
#else
#if !MODULE_EXISTS(../bundled)
require https://example.invalid/unused
#else
require ../bundled as lib
#endif
#endif
""")
    write(app / "main.atl", """from lib.api import score

func main() {
	println(score())
}
""")
    write(bundled / "atl.mod", "module library\n")
    write(bundled / "api.atl", "@pure\nfunc score() int32 => 31\n")
    write(local / "api.atl", "@pure\nfunc score() int32 => 53\n")

    def expect(score, hit=None):
        build(compiler, app, cache, binary, hit=hit)
        actual = run([binary], capture=True).stdout.strip()
        if actual != str(score).encode():
            raise AssertionError(f"Wrong dependency selected: expected {score}, got {actual!r}")

    expect(31, hit=False)
    expect(31, hit=True)
    write(local / "atl.mod", "module library\n")
    expect(53, hit=False)
    expect(53, hit=True)
    write(local / "atl.mod", "invalid manifest\n")
    try:
        build(compiler, app, cache, binary)
    except AssertionError as error:
        if "expected module NAME" not in str(error):
            raise
    else:
        raise AssertionError("A malformed local checkout silently selected another dependency")
    (local / "atl.mod").unlink()
    expect(31)


def import_paths(compiler, root):
    app = root / "paths"
    cache = root / "path-cache"
    out = root / "paths.exe"
    write(app / "atl.mod", "module paths\n")
    code = "@pure\nfunc answer() int32 => 42\n"
    write(app / "ui.atl", code)
    write(app / "main.atl", "from paths.ui import answer\n@pure\nfunc main() int32 => answer()\n")
    # An unreferenced collision must not cause a whole-tree search.
    write(app / "unused.atl", code)
    write(app / "unused/other.atl", code)

    def collision():
        for directory in (cache, root / "cold-paths"):
            try:
                build(compiler, app, directory, out)
            except AssertionError as error:
                if "ambiguous import path" not in str(error) or "ui.atl" not in str(error):
                    raise
            else:
                raise AssertionError("A file and directory claimed the same import path")

    expected = build(compiler, app, cache, out, hit=False)
    build(compiler, app, cache, out, hit=True)
    folder = app / "ui"
    folder.mkdir()
    collision()
    (app / "ui.atl").rename(folder / "export.atl")
    if build(compiler, app, cache, out, hit=False) != expected:
        raise AssertionError("Moving a module entry changed the program")
    build(compiler, app, cache, out, hit=True)
    write(app / "ui.atl", code)
    collision()
    (app / "ui.atl").unlink()
    write(folder / "child.atl", code)
    write(app / "main.atl", "from paths.ui.child import answer\n@pure\nfunc main() int32 => answer()\n")
    build(compiler, app, cache, out, hit=False)
    write(app / "ui.atl", code)
    collision()


def module_visibility(compiler, root):
    app = root / "consumer"
    lib = root / "provider"
    cache = root / "visibility-cache"
    out = root / "visibility.exe"
    write(app / "atl.mod", "module consumer\nrequire ../provider\n")
    write(lib / "atl.mod", "module provider\n")
    declarations = """@internal(module) @pure
func bias() int32 => 7

struct Sample {
	@internal(module) var units int32

	@internal(module) @pure
	func read() int32 => this.units
}
"""
    write(lib / "storage.atl", declarations)
    write(lib / "api.atl", """from provider.storage export Sample, bias

@pure
func value() int32 => Sample{units: bias()}.read()
""")
    public = "from provider.api import value\n\n@pure\nfunc main() int32 => value()\n"
    write(app / "main.atl", public)
    build(compiler, app, cache, out, hit=False)

    def reject_access():
        try:
            build(compiler, app, cache, out)
        except AssertionError as error:
            if "E3207" not in str(error):
                raise
        else:
            raise AssertionError("An internal declaration crossed its visibility boundary")

    for symbol, expression in (("Sample", "Sample{}.read()"), ("Sample", "Sample{}.units"), ("bias", "bias()")):
        write(app / "main.atl", f"from provider.api import {symbol}\n\n@pure\nfunc main() int32 => {expression}\n")
        reject_access()

    write(app / "main.atl", public)
    write(lib / "storage.atl", declarations.replace("@internal(module) var", "@internal var"))
    reject_access()
    write(lib / "storage.atl", declarations)
    if build(compiler, app, cache, out) != reference(compiler, app, root, ()):
        raise AssertionError("Cached module access differs from a clean compilation")


def pooled_literals(compiler, root):
    app = root / "octets"
    cache = root / "octet-cache"
    out = root / "octets.exe"
    write(app / "atl.mod", "module octets\nrequire ../stdlib\n")
    write(app / "payload.atl", r"""@pure
func matches(data byte[], title string) bool => data == b"\xff\x00a" && title == "a\xC2\xA2"
""")
    # Adding a literal in the driver changes the pool index assigned
    # to an unchanged imported syntax tree.
    for i, prefix in enumerate(("", 'const prefix = b"header"\n', 'const prefix = b"other"\n')):
        write(app / "main.atl", "from octets.payload import matches\n\n" + prefix + r"""@pure
func main() int32 => matches(b"\xff\x00a", "a\u00A2") ? 0 : 1
""")
        actual = build(compiler, app, cache, out, hit=False, parsed=1 if i else None)
        if actual != reference(compiler, app, root, ()):
            raise AssertionError("A reused literal referred to another file's pool entry")


def projected_constants(compiler, root):
    app = root / "catalog"
    out = root / "catalog.exe"
    cache = root / "catalog-cache"
    write(app / "atl.mod", "module catalog\nrequire ../stdlib\n")
    write(app / "main.atl", """from catalog.data import names

@pure
func lookup(key string) Result<int32> {
	if index := names.find(key)? {
		return names.values().at(index)
	}
	return -1
}

@pure
func main() int32 => switch lookup("last") {
	.Success(value) => value,
	.Err(_) => 1,
}
""")
    # An unchanged caller can fold a view length when the optimizer
    # splits the descriptor copy. Test growth, shrinkage and relocation.
    for count in (7, 36, 12, 29):
        entries = "".join(f'\t"item{i}": int32({i + 1}),\n' for i in range(count))
        write(app / "data.atl", 'const names := {\n' + entries + '\t"last": int32(0),\n}\n')
        actual = build(compiler, app, cache, out, "-O2", hit=False)
        if actual != reference(compiler, app, root, ("-O2",)):
            raise AssertionError(f"Stale constant after resizing a map to {count + 1} entries")
        run([out])


def sdk_methods(compiler, root):
    app = root / "words"
    cache = root / "method-cache"
    out = root / "words.exe"
    source = app / "main.atl"
    write(app / "atl.mod", "module words\nrequire ../stdlib\n")
    write(source, '@pure\nfunc main() int32 => int32.wrap("abc".len)\n')
    original = build(compiler, app, cache, out, hit=False)

    # Cold and warm builds must both work without the unused modules.
    heap = root / "stdlib/platform/heap.atl"
    cursor = root / "stdlib/text/split.atl"
    allocation, iteration = heap.read_bytes(), cursor.read_bytes()
    for module in (heap, cursor):
        write(module, "unavailable module\n")
    if build(compiler, app, cache, out, hit=True) != original or reference(compiler, app, root, ()) != original:
        raise AssertionError("Reading the length of a literal requested an unused SDK method")

    cursor.write_bytes(iteration)
    write(source, r"""@pure
func main() int32 {
	var size int32
	for line in "x\r\ny".lines() {
		size = unchecked(size + int32.wrap(line.len))
	}
	return size
}
""")
    compiled = build(compiler, app, cache, out, hit=False)
    cursor.write_bytes(iteration + b"\n")
    if build(compiler, app, cache, out, hit=False) != compiled:
        raise AssertionError("An unchanged cursor produced a different program")

    # A structural check alone requires the method signature. Reuse
    # the parsed contract when the application changes.
    write(app / "readable.atl", """from std.text.split import Lines

interface Readable {
	@pure
	func lines() @borrow(this) Lines
}

@pure
func accept<T Readable>(@borrow value T) int32 => 0
""")
    for text in ("a", "other"):
        write(source, f'from words.readable import accept\n\n@pure\nfunc main() int32 => accept("{text}")\n')
        if build(compiler, app, cache, out, hit=False) != reference(compiler, app, root, ()):
            raise AssertionError("The cached contract lost its implicit method dependency")

    heap.write_bytes(allocation)
    # Loading the cursor must leave the array re-export available. The
    # second import reaches it after the cursor's imports were planned.
    write(app / "late.atl", """import std.text.parts as parts

type Items = parts.StringArray
""")
    for imports in (
        "from std.text.parts import StringArray as Items",
        "from words.late import Items",
    ):
        write(source, "from std.text.parts import Part\n" + imports + """

@pure
func length(@borrow items Items) usize => items.len

@pure
func count<T Part>(@borrow value T) usize => value.text().len

@pure
func main() int32 => int32.wrap(count("row"))
""")
        if build(compiler, app, cache, out, hit=False) != reference(compiler, app, root, ()):
            raise AssertionError("A re-export used by a deferred method was lost")

    write(source, """func example() Result<int32> {
	scoped copy := "abc".clone()?
	return int32.wrap(copy.len)
}

func main() int32 {
	result := example()
	if result is Result.Err {
		result.ignore_error()
		return 1
	}
	return result.value
}
""")
    if build(compiler, app, cache, out, hit=False) != reference(compiler, app, root, ()):
        raise AssertionError("Owned string cleanup differs from a fresh build")
    heap.write_bytes(allocation + b"\n")
    build(compiler, app, cache, out, hit=False)


def sdk_receivers(compiler, root):
    app = root / "numbers"
    cache = root / "numbers-cache"
    out = root / "numbers.exe"
    sdk = root / "stdlib"
    write(app / "atl.mod", "module numbers\nrequire ../stdlib\n")
    write(app / "types.atl", "type Sample = int32\n")
    # The constraint's parse signature mentions string. A scalar cast
    # needs neither the parser's receiver methods nor float methods.
    # Keep the consumer isolated from imports in other test files.
    unused = [sdk / name for name in ("numeric/floats.atl", "text/string.atl", "collections/array.atl")]
    originals = {path: path.read_bytes() for path in unused}
    for path in unused:
        write(path, "unused SDK methods\n")
    write(app / "main.atl", """var raw float64 = 34.75

@no_heap
func main() int32 {
	result := int32.try_from(raw)
	if result is Result.Err(_) {
		return -1
	}
	return result.value
}
""")
    if build(compiler, app, cache, out, hit=False) != reference(compiler, app, root, ()):
        raise AssertionError("A checked numeric conversion differs from a fresh build")
    for path, contents in originals.items():
        path.write_bytes(contents)
    build(compiler, app, cache, out, hit=True)
    floats = sdk / "internal/numeric/parse.atl"
    original = floats.read_bytes()
    write(floats, "unused floating point parser\n")
    for value in (14, 23):
        write(app / "main.atl", f"""from numbers.types import Sample

@pure
func main() int32 {{
	number := Sample.parse("{value}")
	if number is Result.Err {{
		number.ignore_error()
		return 1
	}}
	return unchecked(number.value + int32.wrap(float32(0.0).bits()))
}}
""")
        if build(compiler, app, cache, out, hit=False) != reference(compiler, app, root, ()):
            raise AssertionError("Cached static receiver resolution differs from a fresh build")
    floats.write_bytes(original)
    build(compiler, app, cache, out, hit=True)

    # A nonnumeric SDK method may have the same name as a numeric
    # contract. Follow its private calls without selecting either parser.
    write(floats, "unused floating point parser\\n")
    write(app / "main.atl", """from std.net.ip import Ip

@pure
func main() int32 {
	address := Ip.parse("::1")
	if address is Result.Err {
		address.ignore_error()
		return 1
	}
	return address.value.v6 ? 0 : 1
}
""")
    if build(compiler, app, cache, out, hit=False) != reference(compiler, app, root, ()):
        raise AssertionError("An ordinary SDK receiver lost its transitive imports")
    floats.write_bytes(original)
    build(compiler, app, cache, out, hit=True)

    # The concrete integer method appears only on its type. An SDK
    # contract for a different receiver also publishes from_bits.
    integers = sdk / "numeric/integers.atl"
    original = integers.read_bytes()
    write(integers, """from std.numeric.words import as_word
from std.generics import IntegerLike

struct int16 {
	@static @pure
	func wrap<T IntegerLike>(value T) int16 => unchecked(int16(value + value))
}

struct int32 {
	@static @pure
	func wrap<T IntegerLike>(value T) int32 => unchecked(int32(value))

	@pure
	func wrap_add(other int32) int32 => unchecked(this + other)

	@static @pure
	func from_bits(value uint32) int32 => as_word(value)
}
""")
    write(sdk / "numeric/words.atl", "@pure\nfunc as_word(value uint32) int32 => unchecked(int32(value))\n")
    write(app / "main.atl", """@pure
func main() int32 => int32.from_bits(float32.from_bits(3).bits()).wrap_add(2)
""")
    if build(compiler, app, cache, out, hit=False) != reference(compiler, app, root, ()):
        raise AssertionError("A method outside its contract lost a body dependency")
    # The unused int16 body above is invalid for the full constraint.
    # It must stay dormant for int32, then be verified even though this
    # particular int16 invocation supplies an arithmetic type.
    write(app / "main.atl", "@pure\nfunc main() int32 => int32.wrap(42)\n")
    build(compiler, app, cache, out, hit=False)
    write(app / "main.atl", "@pure\nfunc main() int32 => int32(int16.wrap(42))\n")
    try:
        run([compiler, "build", "-cache", cache, "-o", out, app], capture=True)
    except subprocess.CalledProcessError as error:
        if b"integers.atl" not in error.stderr:
            raise
    else:
        raise AssertionError("The selected generic body escaped its independent proof")
    integers.write_bytes(original)


def sdk_alias(compiler, root):
    sdk = root / "stdlib"
    app = root / "alias"
    cache = root / "sdk-cache"
    out = root / "size.exe"
    write(app / "atl.mod", "module alias_test\nrequire ../stdlib\n")
    write(app / "main.atl", """from std.memory.layout import size_of

@pure
func main() int32 => int32(size_of<bytes>())
""")
    # The alias is global, so there is no explicit import of the file
    # defining it. A change to the SDK must still invalidate this use.
    original = build(compiler, app, cache, out, hit=False)
    build(compiler, app, cache, out, hit=True)
    write(sdk / "builtin.atl", "type bytes = uint32\n")
    edited = build(compiler, app, cache, out, hit=False)
    if edited == original or edited != reference(compiler, app, root, ()):
        raise AssertionError("The global alias was not rebuilt from the selected SDK")


def reference(compiler, source, root, flags):
    # The object command bypasses all layers of the application cache.
    obj = root / "reference.o"
    image = root / "reference.exe"
    run([compiler, "obj", *flags, "-o", obj, source])
    run([compiler, "link", obj, image])
    return image.read_bytes()


def shuffle_masks(compiler, source, root, flags):
    assembly = root / "lanes.s"
    run([compiler, "asm", *flags, "-o", assembly, source])
    masks = set()
    for line in assembly.read_text(encoding="utf-8").splitlines():
        parts = line.split(None, 1)
        if parts and parts[0] == "pshufb":
            symbol = re.search(r"\[rip\+(\.Lg\d+)(?:[+-]\d+)?\]", parts[1])
            if not symbol:
                raise AssertionError(f"Expected a relocatable shuffle mask in {line}")
            masks.add(symbol[1])
    return masks


def cpu_profiles(compiler, root):
    # Cross-compile without assuming the test host supports the selected ISA.
    source = root / "lanes"
    cache = root / "cpu-cache"
    image = root / "lanes.bin"
    flags = ("-target", "linux-amd64", "-verify-ir", "-O2")
    profile = ("-cpu", "amd64-v2", *flags)
    write(source / "atl.mod", "module lanes\n")
    write(source / "sample.atl", """from std.simd import U32x4, rotate_right_u32x4 as rotate

@pure
func sample(input U32x4) int32 {
	a := rotate(input, 8)
	b := rotate(input, 16)
	x := a.get(1) ?? 0
	y := b.get(3) ?? 0
	return int32.wrap(x ^ y)
}
""")
    main = source / "main.atl"
    imports = "from lanes.config import seed\nfrom lanes.sample import sample\n"
    write(main, imports + """@pure
func main() int32 => sample(seed())
""")
    data = source / "config.atl"
    write(data, """from std.simd import U32x4
@pure
func seed() U32x4 => U32x4{1, 2, 3, 4}
""")
    baseline = build(compiler, source, cache, image, *flags, hit=False)
    build(compiler, source, cache, image, *flags, "-cpu", "baseline", hit=True)
    if shuffle_masks(compiler, source, root, flags):
        raise AssertionError("The baseline requires SSSE3")
    selected = build(compiler, source, cache, image, *profile, hit=False)
    masks = shuffle_masks(compiler, source, root, profile)
    if len(masks) != 2:
        raise AssertionError(f"Expected two distinct AMD64-v2 shuffle masks, got {masks}")
    if selected == baseline or selected != reference(compiler, source, root, profile):
        raise AssertionError("The selected AMD64 profile did not produce its own program")
    if build(compiler, source, cache, image, *flags, hit=True) != baseline:
        raise AssertionError("A specialized build replaced the baseline")
    # Move both masks. Only sample may hit the native cache, so the reuse
    # count also identifies which function supplied the cached relocations.
    write(main, imports + """@pure
func main() int32 => sample(seed()) ^ 1
""")
    write(data, """from std.simd import U32x4, add_u32x4 as add
const offsets = U32x4{7, 8, 9, 10}

@pure
func initial() U32x4 => U32x4{11, 12, 13, 14}

@pure
func seed() U32x4 => add(initial(), offsets)
""")
    edited = build(compiler, source, cache, image, *profile, hit=False, native=(1, 4))
    moved = shuffle_masks(compiler, source, root, profile)
    if len(moved) != 2 or not masks.isdisjoint(moved):
        raise AssertionError(f"Expected both shuffle symbols to move, got {masks} -> {moved}")
    if edited == selected or edited != reference(compiler, source, root, profile):
        raise AssertionError("Failed to relocate a cached vector permutation")


def erased_payloads(compiler, root):
    # The unchanged producer needs a tag or a callback address depending
    # on how another file uses the result. Both directions must survive
    # reuse of its optimized and native functions.
    source = root / "diagnostics"
    cache = root / "diagnostics-cache"
    out = root / "diagnostics.exe"
    flags = ("-O2", "-verify-ir")
    write(source / "atl.mod", "module diagnostics\n")
    write(source / "detail.atl", """from std.text.format import ReprWriter
from std.generics import type_name

struct PrivateDecodeFailure {
	var code int32

	@readonly
	func repr(@borrow_mut out ReprWriter) Result => out.write("decoder status ", this.code)
}

func failure() Result<Error> => Error.box(PrivateDecodeFailure{code: 41})

@pure
func label() string => type_name<PrivateDecodeFailure>()
""")
    for expression, expected in (
        ("println(view.code)", b"41"),
        ("println(err)", b"decoder status 41"),
        ("println(label())", b"PrivateDecodeFailure"),
        ("println(unchecked(view.code + 1))", b"42"),
    ):
        write(source / "main.atl", f"""from diagnostics.detail import PrivateDecodeFailure, failure{', label' if 'label()' in expression else ''}

func inspect() Result {{
	scoped err := failure()?
	if view := err.get<PrivateDecodeFailure>() {{
		{expression}
	}}
}}

func main() => inspect().ignore_error()
""")
        image = build(compiler, source, cache, out, *flags)
        if image != reference(compiler, source, root, flags):
            raise AssertionError("A payload tag or callback depends on the previous consumer")
        if run([out], capture=True).stdout.strip() != expected:
            raise AssertionError(f"Wrong diagnostic after changing the consumer to {expression}")
        for marker in (b"PrivateDecodeFailure", b"decoder status "):
            if (marker in image) != (marker in expected):
                raise AssertionError(f"Unexpected diagnostic dependency on {marker!r} for {expression}")


def revisions(compiler, root, *flags):
    source = root / "world"
    cache = root / ("revisions" + flags[0])
    out = root / "world.exe"
    write(source / "atl.mod", "module world\n")
    write(source / "scale.atl", """@pure @inline
func scale(x int64) int64 => unchecked(x * 3)
""")
    # A restored file must bind Value to Tile.Value both inside Tile and
    # through the file alias. The intervening sibling has its own Value.
    write(source / "grid.atl", """import world.scale
from std.generics import Any
from std.memory.layout import bit_cast
interface Cell {
	@pure func normalized() Self
	@pure func read() Item
	type Item Any
}

struct Tile {
	@static @pure
	func with_count(n int64) Value => Value{count: n}

	struct Group {
		struct Value {
			var label byte
		}
	}

	struct Value {
		type Item = int64
		var count int64

		@pure func normalized() Tile.Value => this
		@pure func read() Item => this.count
	}
}

type Value = Tile.Value

@pure
func tile<T Cell>(value T) T.Item => value.normalized().read()

@pure
func step(x int64) int64 {
	item := tile<Value>(Tile.with_count(x))
	return scale . scale(bit_cast<int64>(int64[1]{item}))
}
""")
    # Enough independent functions to exercise a large module. Calls span
    # files, with one generic specialization and an inlined dependency.
    lines = ["from world.grid import step"]
    calls = []
    for i in range(160):
        lines.extend(["@pure", f"func work{i}(x int64) int64 => step(unchecked(x + {i})) ^ {17 * i}"])
        calls.append(f"\tx = work{i}(x)")
    lines.extend(["@pure", "func update(x int64) int64 {", *calls, "\treturn x", "}"])
    write(source / "simulation.atl", "\n".join(lines) + "\n")
    write(source / "offset.atl", "@pure\nfunc offset() int64 => 5\n")
    imports = ["from world.simulation import update", "from world.offset import offset"]
    main = """func main() int32 {
	println(update(offset()))
	return 0
}
"""

    def compare():
        image = build(compiler, source, cache, out, *flags, hit=False)
        if image != reference(compiler, source, root, flags):
            raise AssertionError(f"Incremental build differs from direct link for {flags}")
        return run([out], capture=True).stdout

    write(source / "main.atl", "\n".join(imports) + "\n" + main)
    value = compare()
    write(source / "main.atl", "\n".join(reversed(imports)) + "\n" + main)
    if compare() != value:
        raise AssertionError("Changing the file order changed the computation")
    scale = source / "scale.atl"
    write(scale, scale.read_text().replace("x * 3", "x * 3 + 1"))
    if compare() == value:
        raise AssertionError("An inlined dependency edit had no effect")
    write(source / "offset.atl", """@pure
func base_value() int64 => 12

@pure
func offset() int64 => base_value()
""")
    compare()
    # A complete misplaced pack can have a valid checksum. Try both that
    # case and damage to data inside otherwise valid files.
    for extension in ("syntax", "ir", "native", "delta"):
        files = list(cache.glob(f"*.{extension}"))
        if files:
            largest = max(files, key=lambda file: file.stat().st_size)
            data = bytearray(largest.read_bytes())
            data[len(data) // 2] ^= 128
            largest.write_bytes(data)
    write(source / "offset.atl", "@pure\nfunc offset() int64 => 7\n")
    compare()
    packs = [max(cache.glob(f"*.{kind}"), key=lambda file: file.stat().st_size)
             for kind in ("native", "syntax")]
    a, b = (path.read_bytes() for path in packs)
    packs[0].write_bytes(b)
    packs[1].write_bytes(a)
    write(source / "offset.atl", "@pure\nfunc offset() int64 => 9\n")
    compare()


def verify(compiler, work):
    with TemporaryDirectory(dir=work) as directory:
        root = Path(directory)
        exercise(compiler, root)
        if os.name == "nt":
            windows_replacement(compiler, root)
        erased_payloads(compiler, root)
        syntax_inputs(compiler, root)
        add_requirements(compiler, root)
        conditional_requirements(compiler, root)
        import_paths(compiler, root)
        module_visibility(compiler, root)
        shutil.copytree(Path(__file__).resolve().parents[2] / "src/stdlib", root / "stdlib")
        pooled_literals(compiler, root)
        projected_constants(compiler, root)
        sdk_methods(compiler, root)
        sdk_receivers(compiler, root)
        sdk_alias(compiler, root)
        cpu_profiles(compiler, root)
        for level in ("-debug", "-O2", "-O3"):
            revisions(compiler, root, level, "-verify-ir")
    print("Verified relocated checkouts, cache recovery and incremental output")


if __name__ == "__main__":
    verify(Path(sys.argv[1]), Path(sys.argv[2]))

# Compiler and native builds

- A previous ATL compiler seeds a self-hosted build. A distribution contains
  the compiler and standard library sources. Windows uses system DLLs, Linux
  uses system calls and macOS uses libSystem.
- Returning from `func main()` exits with status zero. Use `func main() int32`
  to choose the status. Tests and benchmarks use generated entry points. Calls,
  callbacks, dispatch, cleanup and selected hooks determine which code and
  storage a build needs. `check` checks unused bodies in the loaded project.
  A normal import can leave unused parts of the SDK unloaded.
- Native checks and builds enforce [stack safety](stack.md). Use
  `atl stack-report -calls main.atl` to inspect paths and recursive limits.
  `-timings` includes the time spent on stack analysis.
- `atl check -all src/stdlib` checks every source in a directory tree for
  the selected target. It skips nested modules, hidden directories, tests
  and benchmarks. It does not link an application.
- `-timings` prints completed compiler phases as they finish. The slowest
  function bodies include source locations. Optimization passes report
  elapsed time and invocation count. Flow counters distinguish visits to
  conditions and their leaves. For branch snapshots, compare live locals
  with first writes, saved records and merges. Snapshot bytes count the
  records saved across the run, excluding loop back edges and scratch space.
  Times marked included overlap their
  parent. Cache hits skip work, so compare like builds. Static descriptors
  count toward constants.
- Debug builds include class-qualified DWARF method names and source lines.
  A class hierarchy uses one table pointer per instance. The shared table
  identifies its active layer and supplies live dispatch slots. Release
  dispatch and casts use numeric identities without class or parameter names.
- For lifecycle checks, follow uses of the object through receivers and
  parameters on demand. Cache the dispatch and escape effects of each input
  and propagate changes through a worklist, including recursive call cycles.
- `likely(condition)` and `unlikely(condition)` guide release code layout.
  Error propagation and failed bounds checks already use cold paths.
  `@cold` groups infrequent functions. `@inline` requests bounded expansion.

## Incremental builds

The shared cache lives under `Artoria/native` in the user's cache directory
(`LOCALAPPDATA` on Windows, `~/Library/Caches` on macOS, `XDG_CACHE_HOME`
or `~/.cache` on Linux). Override it with `-cache PATH`. Changing `-o`
or putting each game build in a fresh output directory keeps reuse intact.

For an unchanged build the compiler checks source and manifest contents,
compiler identity, target and build options. After an edit it can reuse
parsed modules, optimized functions and native code while checking the
current dependencies. Debug information also depends on source paths.
A test that observes external state runs again. `test -force` ignores
saved test passes.

## Tests and benchmarks

```atl
import std.testing

@test
func parse_count(@borrow_mut t testing.T) Result {
	count := int32.parse("42")?
	t.check(count == 42, "unexpected count")
}

@bench @no_heap
func count_items(@borrow_mut b testing.B) {
	for b.loop() {
		b.checksum = unchecked(b.checksum + 1)
	}
}
```

A test can omit its context. `t.check` and `t.fail` mark the test failed
and continue. Use `assert(condition)?` to return early. Each test starts
with a fresh context. The runner reports errors, runs subsequent tests
and exits unsuccessfully if any test failed. Call `t.skip(reason)` then
return when an optional dependency is unavailable. A failure takes
precedence over a skip. Neither result is cached.

`atl test -list tests` discovers names. `-explain` shows the build matrix
without executing it. Use `-filter NAME` to narrow the selection, `-jobs N`
to limit concurrent compilers and `-timings` for per-file wall time. Timed runs
print completed batches as they finish. Other runs keep a fixed output order.

An `@test @build` function runs on the host. A `#fixture` below it supplies
the target program. Choose profiles, optimization levels, targets and
reports in `@build`. Use `Project.temporary()` to build more files.
Declare `inputs: ""` only for a self-contained controller. List additional
paths relative to the test file with `\n` between them. Leave `inputs`
out when results depend on external tools, the clock or the network.

```sh
atl test -target linux-arm64 -exec qemu-aarch64 -exec-arg -L -exec-arg /usr/aarch64-linux-gnu tests/ownership
```

The launcher wraps target binaries, including `Project.program` and
nested `Project.tool` runs, tests and benchmarks. Controllers, compile-only
commands and raw `Project.cli` calls run directly. With `-exec`, ATL can
reuse a compiled artifact but always executes it.

## Target selection

Use one `#platform OS_LINUX || OS_MACOS` in the file header to select the entire file.
Comments, blank lines, `#define` and `#undef` may come first. Code, conditional
blocks and global macros end the header.
Use `#ifdef NAME`, `#ifndef NAME`, `#else` and `#endif` inside files and
manifests. Target symbols include `OS_WINDOWS`, `OS_LINUX`, `OS_ANDROID`,
`OS_MACOS`, `OS_FREESTANDING`, `FAMILY_UNIX`, `ARCH_AMD64`, `ARCH_ARM64`,
`ARCH_RISCV64` and `ARCH_LOONG64`. Use `KERNEL_LINUX` to share
system calls between Linux and Android. Build symbols include `TEST`, `DEBUG` and
`RELEASE`. Use `-D NAME` for project symbols. Source analysis accepts custom
OS and architecture names.

## C-style preprocessor macros

ATL supports token substitution. Attributes describe static metadata.
They cannot run user code or generate declarations during compilation.

`#define LIMIT 256` replaces identifier tokens until `#undef LIMIT` or file end.
Omit the body for a flag used by `#ifdef`. Quoted text stays literal. Expressions
inside formatted strings expand. End a line with `\` to continue a definition.
`atl expand [-o output.atl] input.atl` shows one file after preprocessing.

`#define SCALE(x) ((x) * LIMIT)` accepts arguments. Keep `(` adjacent to the
name. Macro names and parameters cannot use keywords, built-in names or
language attributes. A macro cannot overlap a declaration of the same
unqualified name. Use `#undef` to end a definition before reusing its name.
A repeated parameter repeats evaluation. Prefer a function when a value
must be evaluated once.

Use `-D LIMIT=256` for a build-wide value. Only the entry file can use
`#global_define` and `#global_undef`, before its first import or declaration.
Those definitions reach imported source files. Manifests use command-line and
built-in symbols. A local `#undef` hides a global in that file alone.

# Compiler and runtime

- A previous ATL compiler seeds a self-hosted build. The runtime uses explicit
  ownership. Windows uses system DLLs and Linux uses direct system calls.
  macOS calls libSystem through the platform ABI.
- Each build starts from `main`, the entry file's `@test` functions, or the
  runtime exports. Calls, callbacks, cleanup and dynamic dispatch determine
  which bodies and storage are needed. The linker also prunes runtime fragments.
- The only application entry signature is `func main() int32`. The application
  handles failures, chooses what to report and returns an exit status. The
  runtime passes that status to the platform.
- `check` analyzes the entire imported program, including unused bodies.
- Cache hits require matching compiler, target, runtime, build options, module
  manifests and imported file contents. Tests that observe external state run
  again. Use `test -force` to ignore saved passes.
- `build -timings` reports the emitted program code and constants in bytes
  before linking the runtime. Static descriptors are part of the constants.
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

## Tests and benchmarks

```atl
import std.testing

@test
func parse_count(@borrow_mut t testing.T) Result {
	count := int32.parse("42")?
	t.check(count == 42, "unexpected count")
}

@bench
func count_items(@borrow_mut b testing.B) {
	for b.loop() {
		b.checksum = b.checksum.wrap_add(1)
	}
}
```

A test can omit its context. `t.check` and `t.fail` mark the test failed
and continue. Use `assert(condition)?` to return early. Each test starts
with a fresh context. The runner reports errors, runs subsequent tests
and exits unsuccessfully if any test failed.

## Target selection

Use one `#platform linux || macos` in the file header to select the entire file.
Comments, blank lines, `#define` and `#undef` may come first. Code, conditional
blocks and global macros end the header.
Use `#ifdef NAME`, `#ifndef NAME`, `#else` and `#endif` inside files and
manifests. Target symbols include `WINDOWS`, `LINUX`, `ANDROID`, `MACOS`, `UNIX`,
`AMD64`, `ARM64`, `RISCV64`, `LOONG64` and `FREESTANDING`. Use `LINUX_KERNEL` to share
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

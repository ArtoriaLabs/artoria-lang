# Artoria (ATL)

Artoria is a native, cross-platform language with simple and non-bloated syntax and boringly strict safety features such as [mandatory error handling](docs\language-design\errors.md), borrow-checker and arithmetic safety (e.g. overflow/underflow checkers).


You can find a list of reference ecosystems/languages that we've been inspired from in [this list](scripts\external-references.psd1).

The compiler, assembler, linker, runtime and [standard library](src/stdlib)
are written in ATL. A single [release](https://github.com/ArtoriaLabs/artoria-lang/releases)
for your host can target Windows, Linux and macOS on AMD64. The macOS
toolchain runs under Darling on Linux. Native Apple hardware is unverified.

You can find benchmarks and comparisons with different programming languages in [here](https://github.com/ArtoriaLabs/atl-benchmarks).

## Build from source

Use a recent ATL distribution to build the next one. Extract the archive
for your host and run `atl bootstrap -o .local-build/toolchain` from the
repository root. Keep the compiler together with its runtime and libraries.

In PowerShell 7.3+, you can also put the host archive in `.local-build/release`
or put `atl` on PATH, then run

```powershell
./bootstrap.ps1
$atl = ".local-build/toolchain/atl.exe"
& $atl version
& $atl run examples/numbers
& $atl test tests
& $atl build -debug -o .local-build/numbers.exe examples/numbers
```

The script looks in `.local-build/toolchain`, then `.local-build/release`,
then PATH. Use `-Seed <archive-or-executable>` to override it. It checks
archives against [pinned checksums](scripts/bootstrap.sha256). For another
release, pass its published hash with `-Sha256`. ATL compares stages 2 and 3
byte for byte, including both objects and the executable.

## Release

Run `python scripts/release.py --dry-run` to preview the next tag and verify
the builds. `python scripts/release.py` includes all nonignored changes on
`master`, updates `std.version.VERSION`, and publishes the three
distributions and `SHA256SUMS`. It refreshes `.local-build/toolchain` after
publication. The default bump is one patch. Use `--minor` or `--major` for a larger bump.

Git uses the configured `origin`. GitHub uploads use
`.local-private/gh-tokens/release-token.txt`. Rerun after an interrupted
push or upload to resume. `--package-only` builds in `.local-build/packages`
and leaves the release archives untouched.

## Cross-compilation

```powershell
& $atl targets
& $atl build -target linux-amd64 -o .local-build/numbers examples/numbers
& $atl test -c -target linux -o .local-build/linux-tests tests
& $atl bootstrap -target linux -o .local-build/linux
& $atl build -target macos -o .local-build/numbers-mac examples/numbers
```

`build` writes a standalone program. `test -c` writes one executable per test
file without running it. Directory tests recurse through visible subfolders
and keep relative output paths. Both default to `.local-build/OS-ARCH/`. `bootstrap`
creates a complete compiler distribution. Copy that directory to Linux and
run from the repository root there.

```sh
chmod +x .local-build/linux/atl
.local-build/linux/atl bootstrap -o .local-build/native
.local-build/native/atl test tests
.local-build/native/atl build -target windows -o .local-build/numbers.exe examples/numbers
```

The seed builds a host compiler from current ATL sources before target
selection. A new port needs no changes to the seed or a Go installation.

## Working on ATL

- Run `./tests/toolchain/run.ps1` with PowerShell 7.3+ for release, debug,
  rejection, cache, reachability and bootstrap checks. The suite uses GDB,
  readelf and objdump when available.
- A `tests/rejected` fixture must pass with `-D ACCEPT`. Mark the rejected token's
  line with e.g. `// expect-error E1103 5..8` and its origin with
  `// expect-note 9..13` when applicable. Columns count bytes from 1, end excluded.
  Run `& $atl run tests/toolchain/diagnostics -- tests/rejected src/stdlib`
  to check both versions on every target.
- `& $atl check src/compiler` checks all bodies in the import graph.
  `build` and `run` emit only reachable code. Release is the default.
- Use `-timings` for compiler phases, `-force` to rerun cached tests, and
  `-target OS[-ARCH]` to select a target, e.g. `check -target linux src/compiler`.
- `& $atl bench -count 5 atl-benchmarks/common/runtime` runs `@bench` functions in
  `*_bench.atl` files. Use `-time 100ms` or `-n 1000` for adaptive loops.
  Run separately with `-mem` for heap requests and bytes per operation.
  `bench -c` builds a standalone benchmark, including for another target.
- `& $atl run atl-benchmarks/common/compiler/cache.atl -- .local-tmp/graph` generates 8,321
  sources in a fresh directory. Repeat `& $atl build -timings .local-tmp/graph`
  to measure cache validation.
- [Examples](examples) and [tests](tests) show current syntax.
  [Design notes](docs/language-design.md) include proposals.

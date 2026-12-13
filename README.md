# Artoria (ATL)

Artoria is a native, cross-platform language with simple and non-bloated syntax and strict safety features such as [mandatory error handling](docs\language-design\errors.md) (there is no such thing as "panics", everything **has** to be either handled or propagated), borrow-checker and arithmetic safety (e.g. overflow/underflow checkers).


You can find a list of reference ecosystems/languages that we've been inspired from in [this list](scripts\external-references.psd1).

compiler, assembler, linker, runtime and [standard library](src/stdlib) are
written in ATL. Windows AMD64 and Linux AMD64 can build and run the toolchain,
including cross-compiling for each other. The macOS AMD64 target produces
Mach-O executables and toolchains. Native execution on a Mac is unverified.

## Build from source

Run in PowerShell 7.4+ at the repository root.

```powershell
./bootstrap.ps1
$atl = ".local-build/toolchain/atl.exe"
& $atl run examples/numbers
& $atl test tests
& $atl build -debug -o .local-build/numbers.exe examples/numbers
```

A full clone can bootstrap offline. The script reads the compiler snapshot
and matching runtime from `v0.0.1` in local Git history. For a source archive
or shallow clone, pass `-Seed path/to/windows-amd64.zip` from the release, or
`-Seed path/to/atl.exe` for a trusted current compiler. Seed archives are
SHA-256 checked. Stage 2 rebuilds both objects and the executable from current
sources and checks the results byte for byte. Keep the output directory together.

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
- `& $atl check src/compiler` checks all bodies in the import graph.
  `build` and `run` emit only reachable code. Release is the default.
- Use `-timings` for compiler phases, `-force` to rerun cached tests, and
  `-target OS[-ARCH]` to select a target, e.g. `check -target linux src/compiler`.
- `& $atl run atl-benchmarks/common/hash/hashing.atl` compares binary SHA-256 and BLAKE3
  digests. Add `-D HEX` before the filename to include formatting.
  `& $atl run atl-benchmarks/common/hash/stream.atl` hashes a million varied inputs per algorithm.
- `& $atl run atl-benchmarks/common/compiler/cache.atl -- .local-tmp/graph` generates 8,321
  sources in a fresh directory. Repeat `& $atl build -timings .local-tmp/graph`
  to measure cache validation.
- [Examples](examples) and [tests](tests) show current syntax.
  [Design notes](docs/language-design.md) include proposals.

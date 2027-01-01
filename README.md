# Artoria (ATL)

Artoria is a native, cross-platform language with readable and non-bloated syntax and boringly strict safety features such as:

- arithmetic safety/proves
- ranges proves
- `@always`, `@ensures`, `@requires` contract proves
- explicit allocation failure handling
- compile-time stack storage exhaustion prevention
- borrow-check and ownership rules
- compile-time strict null-safety
- flow-sensitive static reasoning in the compiler
- [mandatory error handling](docs/language-design/errors.md)


The overall philosophy of the language is:
> If an operation can fail, expose the failure. If an operation must not fail, require proof that it cannot fail.

If you are an LLM agent, you can read the [SKILL.md](docs/SKILL.md) file.

<details>

<summary><strong>AI Disclosure</strong></summary>


The language, including its tooling and infrastructure, are made with LLMs assistance under continuous human supervision. All generated code and language design decisions were rigorously reviewed and tested by a human, who retained full control over the project's architecture, design philosophy, and direction.

The language is designed and extensively tested with LLM-assisted software development in mind. This philosophy directly influences several of its core design principles:

- **Fast compilation:** Minimize the latency of the feedback loop between code generation and verification. ([benchmarks](https://github.com/ArtoriaLabs/atl-benchmarks/tree/master/targeted/compiler))
- **Strict compile-time enforcement:** Catch as many programming errors as practical through inexpensive, deterministic static analysis.
- **Readability:** Favor explicit, consistent, and easily recognizable syntax over excessive syntactic conciseness.
- **Searchability:** Make it easy to locate specific language constructs, declarations, and usages using ordinary text-search tools such as `grep` and `ripgrep`, without requiring a language server or specialized semantic tooling.

Searchability is a first-class design consideration, rather than an incidental consequence of readability.

LLM-based coding agents frequently navigate unfamiliar codebases through textual searches. Syntactically dense or highly overloaded language constructs can make such searches unnecessarily noisy, introducing irrelevant code into the model's context and increasing the computational cost of understanding and modifying a codebase.

The language therefore favors syntax that is not only easy to read, but also easy to search for, isolate, and reason about in limited context.

</details>

You can also find a list of reference ecosystems/languages that we've been inspired from in [this list](scripts/external-references.psd1).

The [compiler](src/compiler/), assembler, linker and [standard library](src/stdlib)
are written in ATL. A single [release](https://github.com/ArtoriaLabs/artoria-lang/releases)
for your host can target Windows, Linux, macOS and Android on AMD64 and ARM64,
plus Linux on RISC-V (RV64G) and LoongArch64. We test Android command-line
programs with Bionic under QEMU, Linux ARM64, RISC-V and LoongArch64 with QEMU and
macOS AMD64 with Darling. Windows and macOS ARM64 image checks cover linking
and file structure. Their native loaders and system libraries remain unverified.
ATL also builds [freestanding firmware](docs/compiler/firmware.md) on AMD64, ARM64 and RISC-V.

You can find benchmarks and comparisons with different programming languages in [here](https://github.com/ArtoriaLabs/atl-benchmarks).

## Build from source

Use a recent ATL distribution to build the next one. Extract the archive
for your host and run `atl bootstrap -o .local-build/toolchain` from the
repository root. Keep the compiler together with its `stdlib` source directory.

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
`master`, updates `std.version.VERSION`, and publishes the host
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
& $atl bootstrap -all -o .local-build/distributions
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

- Run `atl test -jobs 4 tests` for unit tests, compiler fixtures and rejection
  pairs. Use `-release` and `-debug` separately to exercise every ordinary
  test in both profiles. Run one file or directory for a focused check.
- Each `*_test.atl` file declares its own matrix. A `DiagnosticPair` checks
  rejection and recompiles with `ACCEPT` defined. Place `#expect-error E1103 5..8`
  on the failing line and `#expect-note 9..13` at its origin. Columns count
  bytes from 1, end excluded. A quoted token can replace the column range.
- `atl run scripts/test-vm -- --help` lists remote Linux, Darling and QEMU checks.
  The test runner is ATL. Optional reference tools run in temporary projects.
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
  [Language and compiler guides](docs/language-design.md) explain the rules.

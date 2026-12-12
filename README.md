# Artoria (ATL)

Artoria is a native language designed to be completely cross-platform. Its
compiler, assembler, linker, runtime and [standard library](src/stdlib) are
written in ATL. Windows AMD64 is the platform currently tested end to end.

## Build from source

Run in PowerShell at the repository root.

```powershell
./bootstrap.ps1
$atl = ".local-build/toolchain/atlc.exe"
& $atl run examples/numbers
& $atl test tests
& $atl build -debug -o .local-build/numbers.exe examples/numbers
```

The script checks the SHA-256 of the bundled stage 0 compiler archive. Pass
`-Seed path/to/atlc.exe` to use an existing compiler instead. Stage 1 builds
the toolchain from source and verifies that stage 2 reproduces both objects
and the executable byte for byte. Keep the output directory together.

## Working on ATL

- Run `./tests/toolchain/run.ps1` with PowerShell 7.3+ for release, debug,
  rejection, cache, reachability and bootstrap checks. If present, GDB and
  objdump also inspect the generated program.
- `& $atl check src/compiler` checks all bodies in the import graph.
  `build` and `run` emit only reachable code. Release is the default.
- Use `-timings` for compiler phases, `-force` to rerun cached tests, and
  `-target OS[-ARCH]` to select a target, e.g. `check -target linux src/compiler`.
- [Examples](examples) and [tests](tests) show current syntax.
  [Design notes](docs/language-design.md) include proposals.

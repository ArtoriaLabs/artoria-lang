# Artoria (ATL)

A native programming language for Windows x64. The compiler, x64 encoder, PE linker,
runtime and standard library are written in ATL. The Go compiler seeds the first build.

## Build from source

Run from the repository root in PowerShell with Go 1.26+ and Windows x64 GNU
binutils (`as.exe` and `ld.exe`) on PATH.

```powershell
go run ./cmd/atl bootstrap -timings
$atl = ".local-build\selfhost\atlc.exe"
& $atl run examples\numbers
& $atl test tests
```

Bootstrap compares two native builds of the compiler object, runtime object and
executable byte for byte. Keep `atlc.exe`, `runtime.o` and `stdlib\` together.
That directory can build programs and rebuild the toolchain on Windows 10+ x64
without Go, binutils or a C runtime.

```powershell
& $atl bootstrap -o .local-build\next
& $atl check src\compiler
& $atl build -debug -o .local-build\numbers.exe examples\numbers
& $atl asm -release -o .local-build\compute.s benchmarks\compute.atl
```

The native compiler defaults to release. Use `-debug` for DWARF line information,
`-timings` for phase times and `-force` to rerun cached tests. A directory resolves
to `main.atl` or to its `*_test.atl` suites for `test`.

## Working on ATL

- [Examples](examples) and [executable language tests](tests) show current syntax.
- [Design notes](docs/language-design.md) include proposals for future work.
- [Compiler](src/compiler), [runtime](src/runtime) and [standard library](stdlib) are the native sources.
- `go test ./...` exercises both compilers, bootstrap reproducibility, the cache and debugger information.

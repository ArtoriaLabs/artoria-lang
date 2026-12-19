# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

# Exercise source selection without a distribution for the custom OS.
$source = Join-Path $work 'target.atl'
Set-Content $source @'
// File notices may precede the platform constraint.
/* A block comment
	may span lines. */

#define TARGET_NAME old_name
#undef TARGET_NAME
#define TARGET_NAME main
#platform OS_LINUX || OS_LUNA
#ifdef ARCH_ARM64
func TARGET_NAME() int32 {
	return 0
}
#else
#ifdef OS_LINUX
func TARGET_NAME() int32 {
	return 0
}
#else
func main() int32 {
	wrong_architecture()
	return 0
}
#endif
#endif
'@
& $tool check -target luna-arm64 $source
& $tool check -target linux $source
& $tool test -cache $cache $source
$PSNativeCommandUseErrorActionPreference = $false
$log = & $tool check -target luna-amd64 $source 2>&1
if ($LASTEXITCODE -ne 1 -or "$log" -notmatch 'wrong_architecture') {
    throw "Incorrect platform selection, got $log"
}
Set-Content $source @'
#platform OS_AMD64 && (ARCH_ARM64 || ARCH_RISCV64) && !ARCH_AMD64
#ifdef OS_AMD64
#ifdef ARCH_ARM64
func main() int32 {
	unknown_arm_board()
	return 0
}
#endif
#endif
'@
$log = & $tool check -target amd64-arm64 $source 2>&1
if ($LASTEXITCODE -ne 1 -or "$log" -notmatch 'unknown_arm_board') {
    throw "OS/architecture name collision, got $log"
}
& $tool check -target linux-arm64 $source
if ($LASTEXITCODE -ne 0) {
    throw 'Failed to exclude a custom OS on a matching architecture'
}
foreach ($bad in 'OS_AMD64', 'ARCH_NEW') {
    $log = & $tool check -D $bad $source 2>&1
    if ($LASTEXITCODE -ne 1 -or "$log" -notmatch 'reserved build symbol') {
        throw "Expected a reserved target name for $bad, got $log"
    }
}
foreach ($prefix in @('func before() {}', '#platform OS_LINUX', '#global_define FLAG', "#ifdef OS_LINUX`n#endif")) {
    Set-Content $source "$prefix`n#platform OS_LINUX`nfunc main() int32 {`n`treturn 0`n}"
    $log = & $tool check -target linux $source 2>&1
    if ($LASTEXITCODE -ne 1 -or "$log" -notmatch '#platform') {
        throw "Expected a misplaced or repeated platform constraint after $prefix, got $log"
    }
}
$PSNativeCommandUseErrorActionPreference = $true

# Cross builds must select the same runtime for a direct build and a
# separately linked application. The foreign executable is never run here.
foreach ($system in 'linux', 'macos') {
    $dist = Join-Path $work $system
    & $tool bootstrap -target "$system-amd64" -o $dist
    & $tool build -cache $cache -target $system -o "$dist/cross" src/compiler
    Assert-SameFile "$dist/atl" "$dist/cross"
    & $tool bench -mem -c -target $system -cache $cache -o "$dist/runner" tests/toolchain/fixtures/runner_bench.atl
    & $tool obj -bench -mem -target $system tests/toolchain/fixtures/runner_bench.atl "$dist/runner.o"
    & $tool link "$dist/runner.o" "$dist/runtime-mem.o" "$dist/measured"
    Assert-SameFile "$dist/runner" "$dist/measured"
    & $tool build -target $system -debug -cache $cache -o "$dist/debug" examples/numbers
    & $tool obj -target $system -debug examples/numbers "$dist/numbers.o"
    & $tool link "$dist/numbers.o" "$dist/runtime.o" "$dist/linked"
    Assert-SameFile "$dist/debug" "$dist/linked"
}
& $tool test -c -target linux -cache $cache -o "$work/paths" tests/stdlib/paths_test.atl
& $tool test -c -target linux -cache $cache -o "$work/batch" tests
Assert-SameFile "$work/paths" "$work/batch/stdlib/paths_test"
& $tool test -c -cache $cache -o "$work/paths.exe" tests/stdlib/paths_test.atl
& "$work/paths.exe"
if (Get-Command readelf -ErrorAction SilentlyContinue) {
    foreach ($file in "$work/linux/cross", "$work/linux/linked") {
        $image = & readelf --lint -lW $file
        if ("$image" -notmatch 'LOAD.*R E' -or "$image" -match 'INTERP|RWE|DYNAMIC') {
            throw "Expected a static ELF image with separate code and data, got $image"
        }
    }
    $lines = & readelf --debug-dump=decodedline "$work/linux/linked"
    if ("$lines" -notmatch 'main\.atl\s+[1-9]\d*\s+0x') {
        throw 'ELF debug information is missing source rows'
    }
}
$inspector = Get-Command llvm-objdump -ErrorAction SilentlyContinue
if (!$inspector -and $env:ProgramFiles) {
    $inspector = Get-Command "$env:ProgramFiles/LLVM/bin/llvm-objdump.exe" -ErrorAction SilentlyContinue
}
if ($inspector) {
    $image = & $inspector --macho --dylibs-used --bind --rebase --exports-trie "$work/macos/cross"
    if ("$image" -notmatch '/usr/lib/libSystem\.B\.dylib' -or
        "$image" -notmatch '__mh_execute_header' -or
        "$image" -notmatch '__DATA_CONST\s+__const\s+\S+\s+pointer' -or
        "$image" -notmatch '__DATA_CONST\s+__got\s+\S+\s+pointer') {
        throw 'Mach-O exports, imports or pointer relocations are missing'
    }
}
Write-Output 'Verified platform selection and Linux and macOS AMD64 cross linking'

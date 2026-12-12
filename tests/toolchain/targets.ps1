# Exercise source selection without a distribution for the custom OS.
$source = Join-Path $work 'target.atl'
Set-Content $source @'
#platform linux || luna
#ifdef ARM64
func main() {}
#else
#ifdef LINUX
func main() {}
#else
func main() { wrong_architecture() }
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
$PSNativeCommandUseErrorActionPreference = $true

# Cross builds must select the same runtime for a direct build and a
# separately linked application. The foreign executable is never run here.
$linux = Join-Path $work 'linux'
& $tool bootstrap -target linux-amd64 -o $linux
& $tool build -cache $cache -target linux-amd64 -o "$work/cross" src/compiler
Assert-SameFile "$linux/atlc" "$work/cross"
& $tool test -c -target linux -cache $cache -o "$work/paths" tests/paths_test.atl
& $tool test -c -target linux -cache $cache -o "$work/batch" tests
Assert-SameFile "$work/paths" "$work/batch/paths_test"
& $tool test -c -cache $cache -o "$work/paths.exe" tests/paths_test.atl
& "$work/paths.exe"
& $tool build -target linux -debug -cache $cache -o "$work/debug" examples/numbers
& $tool obj -target linux -debug examples/numbers "$work/linux.o"
& $tool link "$work/linux.o" "$linux/runtime.o" "$work/linked"
Assert-SameFile "$work/debug" "$work/linked"
if (Get-Command readelf -ErrorAction SilentlyContinue) {
    foreach ($file in "$work/cross", "$work/linked") {
        $image = & readelf --lint -lW $file
        if ("$image" -notmatch 'LOAD.*R E' -or "$image" -match 'INTERP|RWE|DYNAMIC') {
            throw "Expected a static ELF image with separate code and data, got $image"
        }
    }
    $lines = & readelf --debug-dump=decodedline "$work/linked"
    if ("$lines" -notmatch 'main\.atl\s+[1-9]\d*\s+0x') {
        throw 'ELF debug information is missing source rows'
    }
}
Write-Output 'Verified platform selection and Linux AMD64 cross linking'

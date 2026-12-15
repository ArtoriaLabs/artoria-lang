# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

$project = Join-Path $work 'reachability'
$null = New-Item -ItemType Directory -Path $project
Set-Content "$project/atl.mod" 'module probe'
Set-Content "$project/main.atl" @'
from probe.util import used

#define CHECK(value) assert(value == EXPECTED)
#ifndef EXPECTED
#define EXPECTED 42
#endif

#ifndef PAYLOAD
#define PAYLOAD 57
#endif

const choices := {"one": 1, "two": PAYLOAD, "three": 3}

#ifndef DECL
#define DECL func
#define ENTRY main
#endif

DECL ENTRY() int32 {
    CHECK(used())
    assert(choices.len == 3 && choices.contains("two"))
    println(os.build_id())
    return 0
}
'@
Set-Content "$project/util.atl" @'
@private
const (
    start int32 = 40
    answer = start + 2
)

func used() int32 {
    return answer
}
'@
Set-Content "$project/hidden.atl" @'
from probe.util import answer
func main() int32 {
    println(answer)
    return 0
}
'@
Assert-Rejected (Get-Item "$project/hidden.atl") '-release'
& $tool obj $project "$work/small.o"
# An expanded build with different unobserved values must produce the
# same object when only membership and the constant length are needed.
& $tool expand -D DECL=func -D ENTRY=main -D EXPECTED=42 -D PAYLOAD=99 -o "$project/expanded.atl" "$project/main.atl"
& $tool obj "$project/expanded.atl" "$work/expanded.o"
Assert-SameFile "$work/small.o" "$work/expanded.o"
$identity = & $tool run -cache $cache $project
Set-Content "$project/unimported.atl" 'invalid syntax outside the graph'
Add-Content "$project/util.atl" @'
const dormant = uint64[65536]{12345}
var unused string = "unused global data"
var empty uint8[1048576]

@inline
func never() {
    println("dead inline marker")
}

func dead() {
    println("dead function marker")
    never()
}

func unreachable() {
    no_such_function()
}
'@
& $tool obj $project "$work/pruned.o"
Assert-SameFile "$work/small.o" "$work/pruned.o"
$pruned = & $tool run -cache $cache $project
if ($identity -notmatch '^[a-f0-9]{64}$' -or $pruned -ne $identity) {
    throw 'The build ID should identify the linked image independently of dormant code'
}
& $tool build -debug -cache $cache -o "$work/different.exe" $project
if ((& "$work/different.exe") -eq $identity) {
    throw 'Different linked images shared a build ID'
}
Assert-Rejected (Get-Item "$project/main.atl") '-release'
# An unrelated implementer cannot reach a cast through another interface.
# Any traversal into a dormant body here fails with an unresolved call.
$dynamic = Get-Item "$PSScriptRoot/fixtures/reachability.atl"
& $tool run -cache $cache $dynamic.FullName
& $tool run -debug -cache $cache $dynamic.FullName
Assert-Rejected $dynamic '-release'
Write-Output 'Verified per-file compilation and dead code elimination'

$dest = Join-Path $work 'ATL 工具'
$oldPath = $env:PATH
try {
    $env:PATH = ''
    & $tool bootstrap -o $dest
    $next = Join-Path $dest 'atl.exe'
    & $next build -cache $cache src/compiler "$dest/rebuilt.exe"
    Assert-SameFile $next "$dest/rebuilt.exe"
    & $next build -debug -cache $cache examples/numbers "$work/direct.exe"
    & $next obj -debug examples/numbers "$work/program.o"
    & $next link "$work/program.o" "$dest/runtime.o" "$work/linked.exe"
    Assert-SameFile "$work/direct.exe" "$work/linked.exe"
} finally {
    $env:PATH = $oldPath
}

if (Get-Command objdump -ErrorAction SilentlyContinue) {
    $headers = & objdump -h -p "$work/linked.exe"
    $dlls = $headers | Select-String 'DLL Name:'
    if (!$dlls -or ($dlls -notmatch '(kernel32|bcrypt)\.dll\s*$') -or
        "$headers" -notmatch '\.pdata' -or "$headers" -notmatch '\.debug_line') {
        throw 'Invalid imports or missing unwind and line information'
    }
}
if (Get-Command gdb -ErrorAction SilentlyContinue) {
    Push-Location $work
    try {
        Set-Content 'lines.gdb' 'info line increment', 'info line main'
        $lines = & gdb -batch -nx -q -x lines.gdb linked.exe
    } finally {
        Pop-Location
    }
    if (($lines -match 'main\.atl.*address').Count -ne 2) {
        throw "Debugger could not locate caller and callee in main.atl, got $lines"
    }
}
Write-Output 'Verified standalone bootstrap and debug object round trip'

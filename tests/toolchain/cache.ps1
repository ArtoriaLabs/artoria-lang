# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

# Called by run.ps1, with its own empty project and cache.
$project = Join-Path $work 'modules'
$library = Join-Path $project 'shared 计数'
foreach ($dir in $library, "$project/v1", "$project/v2") {
    $null = New-Item -ItemType Directory -Path $dir
}

function Assert-TestRun([bool] $Success, [bool] $Cached, [string[]] $Flags = @()) {
    $PSNativeCommandUseErrorActionPreference = $false
    $log = & $tool test -cache $cache @Flags "$project/suite.atl" 2>&1
    $hit = "$log".Contains('(cached)')
    if (($LASTEXITCODE -eq 0) -ne $Success -or $hit -ne $Cached -or
        (!$hit -and "$log" -notmatch 'test check_answer')) {
        throw "Expected success=$Success cached=$Cached, got $log"
    }
}

function Set-Dependency($File, $Source) {
    $stamp = (Get-Item -LiteralPath $File).LastWriteTimeUtc
    Set-Content -LiteralPath $File -Value $Source
    (Get-Item -LiteralPath $File).LastWriteTimeUtc = $stamp
}

Set-Content "$project/atl.mod" 'module project'
Set-Content "$project/suite.atl" @'
#ifndef EXPECTED
#define EXPECTED 42
#endif
import std.os.arguments as os
from project.lib import read as answer

@pure func constant() int32 {
	return 42
}

@no_heap func unused() int32 {
	return os.arg_count()
}

@test @no_heap
func check_answer() Result {
#ifdef ALTERNATIVE
	assert(answer() != EXPECTED)?
#else
	assert(answer() == EXPECTED)?
#endif
}
'@
Set-Content "$project/lib.atl" @'
from project.suite import constant
@no_heap func read() int32 {
	return constant()
}
'@
# Compiling a test must neither execute it nor mark it as passed.
& $tool test -c -cache $cache -o "$work/compile-only.exe" "$project/suite.atl"
Assert-TestRun $true $false
Assert-TestRun $true $true
Assert-TestRun $true $false '-force'
Assert-TestRun $false $false @('-D', 'ALTERNATIVE')
Assert-TestRun $true $false @('-D', 'EXPECTED=42')
Assert-TestRun $true $true @('-D', 'EXPECTED=42')
Assert-TestRun $false $false @('-D', 'EXPECTED=43')
Assert-TestRun $true $true

Set-Content "$project/lib.atl" @'
from project.nested import value
@no_heap func read() int32 {
	return value()
}
'@
Set-Content "$project/nested.atl" '@pure func value() int32 { return 42 }'
Assert-TestRun $true $false
Assert-TestRun $true $true
Set-Dependency "$project/nested.atl" '@pure func value() int32 { return 43 }'
Assert-TestRun $false $false
Assert-TestRun $false $false

# External reads through inline expansion and deferred cleanup prevent reuse.
Set-Content "$project/lib.atl" 'import std.os.arguments as os', '@inline @no_heap func read() int32 { return os.arg_count().wrap_add(42) }'
Assert-TestRun $true $false
Assert-TestRun $true $false
Set-Content "$project/lib.atl" @'
import std.os.clock as os
@no_heap func audit() {
	_ = os.monotonic_ns()
}
@no_heap func read() int32 {
	defer audit()
	return 42
}
'@
Assert-TestRun $true $false
Assert-TestRun $true $false

# Redirect a transitive import by changing only a dependency manifest.
Set-Content "$project/atl.mod" @'
module project
require "./shared 计数"
'@
Set-Content "$project/lib.atl" @'
from library.client import query
@no_heap func read() int32 {
	return query()
}
'@
Set-Content "$library/atl.mod" "module library`nrequire ../v1 as api"
Set-Content "$library/client.atl" @'
from api.data import value
@pure func query() int32 {
	return value()
}
'@
Set-Content "$project/v1/atl.mod" "module data`nrequire ../ as app"
Set-Content "$project/v1/data.atl" @'
from app.suite import constant
@pure func value() int32 {
	return constant()
}
'@
Set-Content "$project/v2/atl.mod" 'module data'
Set-Content "$project/v2/data.atl" '@pure func value() int32 { return 41 }'
Assert-TestRun $true $false
Assert-TestRun $true $true
Set-Dependency "$library/atl.mod" "module library`nrequire ../v2 as api"
Assert-TestRun $false $false
Set-Dependency "$project/v2/data.atl" '@pure func value() int32 { return 42 }'
Assert-TestRun $true $false
Assert-TestRun $true $true
# Both spellings of a directory entry must share state. Adding a direct
# file redirects the short import even when every old dependency is unchanged.
$null = New-Item -ItemType Directory -Path "$project/counts"
Set-Content "$project/counts/export.atl" @'
from std.time import Duration

var counter int32 = 41

@no_heap func increment() {
	counter = counter.wrap_add(1)
}

@no_heap func current() int32 {
	return counter
}
'@
Set-Content "$project/lib.atl" @'
import project.counts
from project.counts.export import increment
@no_heap func read() int32 {
	increment()
	return counts.current()
}
'@
Assert-TestRun $true $false
Assert-TestRun $true $true
Set-Content "$project/counts.atl" '@no_heap func current() int32 { return 40 }'
Assert-TestRun $false $false
Set-Dependency "$project/counts.atl" '@no_heap func current() int32 { return 42 }'
Assert-TestRun $true $false
Assert-TestRun $true $true

# The permitted import reaches the directory entry first. A shared file ID
# does not grant the next importer access, even for a matching path prefix.
$null = New-Item -ItemType Directory -Path "$project/render/internal", "$project/rendering"
Set-Content "$project/render/internal/export.atl" '@pure func count() int32 { return 21 }'
Set-Content "$project/render/export.atl" 'from project.render.internal export count'
Set-Content "$project/rendering/export.atl" 'from project.render export count'
Set-Content "$project/lib.atl" @'
import project.render
import project.rendering
@no_heap func read() int32 {
	return render.count().wrap_add(rendering.count())
}
'@
Assert-TestRun $true $false
Assert-TestRun $true $true
Set-Dependency "$project/rendering/export.atl" 'from project.render.internal export count'
Assert-Diagnostic "$project/lib.atl" 'E3217'

# An alias gives no extra rights, even when the other module is physically
# nested inside the directory containing the internal implementation.
$null = New-Item -ItemType Directory -Path "$project/internal"
Set-Content "$project/internal/data.atl" '@pure func number() int32 { return 42 }'
Set-Content "$project/v1/data.atl" 'from app.internal.data export number'
Assert-Diagnostic "$project/v1/data.atl" 'E3217'
Write-Output 'Verified test caching and dependency changes'

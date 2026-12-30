#requires -Version 7.3
# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

param([string] $Compiler = '.local-build/toolchain/atl.exe')

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$tool = (Get-Item -LiteralPath $Compiler).FullName
$root = (Get-Item -LiteralPath (Join-Path $PSScriptRoot '../..')).FullName
$work = Join-Path $root ".local-tmp/test $(New-Guid)"
$cache = Join-Path $work 'cache 计数'
$null = New-Item -ItemType Directory -Path $work

function Assert-SameFile($Left, $Right) {
    if ((Get-FileHash -LiteralPath $Left).Hash -ne (Get-FileHash -LiteralPath $Right).Hash) {
        throw "Different files $Left and $Right"
    }
}

function Assert-Diagnostic([string] $Path, [string] $Rule, [switch] $WithNote) {
    $PSNativeCommandUseErrorActionPreference = $false
    $output = & $tool check $Path 2>&1
    if ($LASTEXITCODE -ne 1 -or "$output" -notmatch "\.atl:\d+:\d+: $($Rule):" -or
        ($WithNote -and "$output" -notmatch '\.atl:\d+:\d+: note:')) {
        throw "Expected $Rule checking $Path, got $output"
    }
}

Push-Location $root
try {
    & $tool check src/compiler
    & $tool test -force -cache $cache tests
    & $tool test -force -debug -cache $cache tests
    foreach ($example in Get-ChildItem examples -Directory) {
        & $tool run -cache $cache $example.FullName
    }
    Assert-Diagnostic 'tests/rejected/borrowing/borrowed_diagnostic.atl' 'E1103' -WithNote
    & $tool run -cache $cache tests/toolchain/diagnostics -- tests/rejected src/stdlib
    & "$PSScriptRoot/cache.ps1"
    & "$PSScriptRoot/bench.ps1"
    if (Get-Command python -ErrorAction SilentlyContinue) {
        python -B "$PSScriptRoot/arithmetic.py" $tool $work
        python -B "$PSScriptRoot/cleanup.py" $tool $work
        python -B "$PSScriptRoot/compression_streams.py" $tool $work
        python -B "$PSScriptRoot/database.py" $tool $work
        python -B "$PSScriptRoot/encoding.py" $tool $work
        python -B "$PSScriptRoot/incremental.py" $tool $work
        python -B "$PSScriptRoot/network.py" $tool $work
        python -B "$PSScriptRoot/objects.py" $tool $work
        python -B "$PSScriptRoot/optimizer.py" $tool $work
        python -B "$PSScriptRoot/process_exit.py" $tool $work
        python -B "$PSScriptRoot/providers.py" $tool $work
        python -B "$PSScriptRoot/specialization.py" $tool $work
        python -B "$PSScriptRoot/stack.py" $tool $work
        python -B "$PSScriptRoot/standalone.py" $tool $work
        python -B "$PSScriptRoot/backends.py" $tool $work
        python -B "$PSScriptRoot/cross.py" $tool $work
    }
    & "$PSScriptRoot/output.ps1"
    & "$PSScriptRoot/targets.ps1"
} finally {
    Pop-Location
}

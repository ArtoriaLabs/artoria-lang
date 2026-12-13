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

function Assert-Rejected($File, $Mode) {
    $PSNativeCommandUseErrorActionPreference = $false
    $output = & $tool check $Mode $File.FullName 2>&1
    if ($LASTEXITCODE -ne 1 -or "$output" -notmatch '\.atl:[1-9]\d*:[1-9]\d*:') {
        throw "Expected a located diagnostic for $File ($Mode), got $output"
    }
}

Push-Location $root
try {
    & $tool check src/compiler
    & $tool check -runtime src/runtime
    & $tool test -force -cache $cache tests
    & $tool test -force -debug -cache $cache tests
    foreach ($example in Get-ChildItem examples -Directory) {
        & $tool run -cache $cache $example.FullName
    }
    $rejections = Get-ChildItem tests/rejected -Recurse -Filter '*.atl' -File
    if (!$rejections) {
        throw 'Missing rejection corpus'
    }
    foreach ($file in $rejections) {
        # A parse error should never count as an ownership or type check.
        $null = & $tool parse $file.FullName
        Assert-Rejected $file '-release'
        Assert-Rejected $file '-debug'
    }
    Write-Output "Verified $($rejections.Count) rejections in both modes"
    & "$PSScriptRoot/cache.ps1"
    & "$PSScriptRoot/bench.ps1"
    if (Get-Command python -ErrorAction SilentlyContinue) {
        python -B "$PSScriptRoot/arithmetic.py" $tool $work
        python -B "$PSScriptRoot/encoding.py" $tool $work
        python -B "$PSScriptRoot/network.py" $tool $work
    }
    & "$PSScriptRoot/output.ps1"
    & "$PSScriptRoot/targets.ps1"
} finally {
    Pop-Location
}

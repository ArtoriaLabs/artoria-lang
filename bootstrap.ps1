#requires -Version 7.3
# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

param(
    [string] $Seed,
    [string] $OutputDirectory,
    [string] $Target,
    [string] $Sha256
)

$ErrorActionPreference = 'Stop'
$binary = if ($IsWindows) { 'atl.exe' } else { 'atl' }
$arch = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture) {
    'X64' { 'amd64' }
    'Arm64' { 'arm64' }
    'RiscV64' { 'riscv64' }
    'LoongArch64' { 'loong64' }
    default { throw "Unsupported bootstrap architecture $_" }
}
$archive = if ($IsWindows) {
    "atl-windows-$arch.zip"
} elseif ($IsMacOS) {
    "atl-macos-$arch.tar.gz"
} else {
    "atl-linux-$arch.tar.gz"
}

if (!$Seed) {
    # Continue from the last local build when the compiler has started
    # using syntax newer than the published archive.
    $local = Join-Path $PSScriptRoot ".local-build/toolchain/$binary"
    $release = Join-Path $PSScriptRoot ".local-build/release/$archive"
    if (Test-Path -LiteralPath $local -PathType Leaf) {
        $Seed = $local
    } elseif (Test-Path -LiteralPath $release -PathType Leaf) {
        $Seed = $release
    } else {
        $Seed = (Get-Command $binary -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
    }
    if (!$Seed) {
        throw "Pass -Seed with a recent $binary or the $archive release, or put the archive in .local-build/release."
    }
}

$Seed = (Get-Item -LiteralPath $Seed).FullName
$packed = $Seed -like '*.zip' -or $Seed -like '*.tar.gz'
if ($packed -and !$Sha256) {
    foreach ($line in Get-Content -LiteralPath "$PSScriptRoot/scripts/bootstrap.sha256") {
        $hash, $name = $line -split '  '
        if ($name -eq $archive) {
            $Sha256 = $hash
            break
        }
    }
    if (!$Sha256) {
        throw "No pinned checksum for $archive. Pass -Sha256 with its release checksum."
    }
}
if ($Sha256 -and (Get-FileHash -LiteralPath $Seed -Algorithm SHA256).Hash -ne $Sha256) {
    throw "ATL seed failed SHA-256 verification. For another release, pass -Sha256 with its published checksum."
}
if ($packed) {
    $work = Join-Path $PSScriptRoot ".local-tmp/bootstrap-$(New-Guid)"
    $null = New-Item -ItemType Directory -Path $work
    if ($IsWindows) {
        Expand-Archive -LiteralPath $Seed -DestinationPath $work
    } else {
        & tar -xzf $Seed -C $work
        if ($LASTEXITCODE) {
            throw 'Could not extract the ATL distribution.'
        }
    }
    $Seed = Join-Path $work $binary
}

# The ATL driver owns all stages, including target selection and verification.
if (!$Target -and !$OutputDirectory) {
    $OutputDirectory = Join-Path $PSScriptRoot '.local-build/toolchain'
}
# Windows keeps the parent executable locked until all stages return.
if ($IsWindows -and !$packed -and $OutputDirectory) {
    $destination = Join-Path $OutputDirectory $binary
    if ((Test-Path -LiteralPath $destination) -and (Get-Item -LiteralPath $destination).FullName -eq $Seed) {
        $work = Join-Path $PSScriptRoot ".local-tmp/bootstrap-$(New-Guid)"
        $null = New-Item -ItemType Directory -Path $work
        Copy-Item -LiteralPath $Seed -Destination $work
        $runtime = Join-Path (Split-Path -Parent $Seed) 'runtime.o'
        if (Test-Path -LiteralPath $runtime) {
            Copy-Item -LiteralPath $runtime -Destination $work
        }
        $Seed = Join-Path $work $binary
    }
}

$options = @('bootstrap', '-timings')
if ($Target) {
    $options += '-target', $Target
}
if ($OutputDirectory) {
    $options += '-o', $OutputDirectory
}
& $Seed @options $PSScriptRoot
if ($LASTEXITCODE) {
    throw "ATL bootstrap failed with exit code $LASTEXITCODE"
}

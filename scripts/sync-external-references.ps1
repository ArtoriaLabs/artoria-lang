#requires -Version 7.4
# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

param(
    [string[]] $Only
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Join-Path $PSScriptRoot '../external-references'
$references = Import-PowerShellDataFile (Join-Path $PSScriptRoot 'external-references.psd1')
$limit = 500000000

function Invoke-ReferenceGit {
    for ($attempt = 1; ; $attempt++) {
        try {
            git @args
            return
        } catch {
            if ($attempt -ge 3) {
                throw
            }
            Write-Warning "Git failed. Retrying in $($attempt * 5) seconds."
            Start-Sleep -Seconds ($attempt * 5)
        }
    }
}

$deviceName = '(^|/)(CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|(?:COM|LPT)[1-9¹²³]) *(?=\.|/|$)'
$invalidName = '[<>:"\\|?*\x00-\x1f]|[ .](?=/|$)'

function Get-ConflictingPaths($Directory, $Revision, $Patterns) {
    $ignoreCase = (git -C $Directory config --bool --default false core.ignorecase) -eq 'true'
    if (!$IsWindows -and !$ignoreCase) {
        return
    }

    # Match Git's actual sparse selection before it tries to write the incoming tree.
    $rules = Join-Path $Directory '.git/info/atl-sparse-rules'
    try {
        Set-Content -LiteralPath $rules -Value $Patterns
        $selected = git -C $Directory ls-tree -r -z --name-only $Revision |
            git -C $Directory sparse-checkout check-rules --no-cone -z --rules-file $rules
    } finally {
        Remove-Item -LiteralPath $rules
    }

    $seen = @{}
    foreach ($path in $selected -split "`0") {
        if (!$path) {
            continue
        }
        if ($IsWindows -and ($path -match $deviceName -or $path -match $invalidName)) {
            $path
        } elseif ($ignoreCase) {
            # PowerShell hashtable keys are case-insensitive. Export both spellings.
            if (!$seen.ContainsKey($path)) {
                $seen[$path] = $path
                continue
            }
            if ($seen[$path]) {
                $seen[$path]
                $seen[$path] = $null
            }
            $path
        }
    }
}

function Export-ConflictingSources($Directory, $Paths) {
    if (!$Paths) {
        return
    }
    # Partial clones otherwise fetch each skipped blob in a separate connection.
    $objects = git -C $Directory --literal-pathspecs ls-tree --format='%(objectname)' HEAD -- @Paths
    $local = @($objects | git -C $Directory --no-lazy-fetch cat-file --batch-check='%(objectname)')
    $missing = @($local -like '* missing' -replace ' missing$', '')
    if ($missing) {
        # Request the objects directly, without negotiating commit history for blob IDs.
        Invoke-ReferenceGit -C $Directory -c fetch.negotiationAlgorithm=noop fetch origin `
            --no-tags --no-write-fetch-head --recurse-submodules=no --filter=blob:none @missing
    }

    $variants = @{}
    foreach ($path in $Paths) {
        $safe = $path -replace $deviceName, '$1_$2' -replace $invalidName, '_'
        $variants[$safe]++
        $destination = Join-Path "$Directory.portable/$($variants[$safe])" $safe
        $null = New-Item -ItemType Directory -Force -Path (Split-Path $destination -Parent)
        # PowerShell 7.4 redirects native output byte-for-byte.
        git -C $Directory cat-file blob "HEAD:$path" > $destination
    }
    Write-Host "  Preserved $($Paths.Count) conflicting paths in $Directory.portable"
}

function Set-ReferenceSources($Directory, $Reference, $Revision) {
    $patterns = @(
        foreach ($path in $Reference.Paths) {
            "/$path"
        }
        '!testdata/', '!test_data/', '!tests/', '!test/', '!unittests/', '!*_corpus/'
        '!*.a', '!*.bc', '!*.bin', '!*.dll', '!*.dylib', '!*.exe', '!*.jar', '!*.lib'
        '!*.o', '!*.obj', '!*.pdb', '!*.so', '!*.syso', '!*.wasm', '!*.whl'
        '!*.bz2', '!*.gz', '!*.tar', '!*.xz', '!*.zip', '!*.zst'
        '!*.bmp', '!*.gif', '!*.icns', '!*.ico', '!*.jpg', '!*.png', '!*.ttf', '!*.woff*'
        '!*.docx', '!*.pdf', '!*.vsd', '!*.pgo', '!*.icu', '!*.nrm', '!*.spp', '!*.nlp'
        '!*.npy', '!*.npz', '!*.ipynb', '!*.pkl', '!*.onnx', '!*.pt', '!*.txtpb'
        '!*.md', '!*.rst', '!*.doc', '!*.svg', '!*.html', '!README*'
        foreach ($path in $Reference.Exclude) {
            "!$path"
        }
        foreach ($file in $Reference.Include) {
            "/$file"
        }
        '/LICENSE*', '/COPYING*', '/NOTICE*', '/COPYRIGHT*', '/AUTHORS*'
    )
    $conflicts = @(Get-ConflictingPaths $Directory $Revision $patterns)
    foreach ($path in $conflicts) {
        $literal = $path -replace '([\\*?\[])', '\$1'
        $patterns += "!/$literal"
    }
    $patterns | git -C $Directory sparse-checkout set --no-cone --stdin
    return $conflicts
}

function Confirm-ReferenceOrigin($Directory, $Url) {
    if (!(Test-Path -LiteralPath "$Directory/.git" -PathType Container)) {
        throw "Expected a Git clone in $Directory"
    }
    $origin = git -C $Directory remote get-url origin
    if ($origin -ne $Url) {
        throw "Expected $Url in $Directory, found $origin"
    }
}

function Get-ReferencePackSize($Directory) {
    $packs = Get-ChildItem -LiteralPath "$Directory/.git/objects/pack" -Filter '*.pack'
    return ($packs | Measure-Object Length -Sum).Sum
}

function New-ReferenceClone($Directory, $Reference, $Url) {
    # Keep a completed clone if the initial sparse checkout loses its connection.
    $partial = "$Directory.partial"
    if (!(Test-Path -LiteralPath $partial)) {
        $metadata = Invoke-RestMethod "https://api.github.com/repos/$($Reference.Repository)" -MaximumRetryCount 2
        if (!$metadata.size) {
            throw "GitHub did not report a size for $Url"
        }
        # Fetch file contents only for sparse paths, even when keeping every commit.
        $options = @('--no-checkout', '--filter=blob:none', '-c', 'core.longpaths=true', '-c', 'core.autocrlf=false')
        if ($metadata.size * 1KB -lt $limit) {
            Write-Host "  GitHub reports $($metadata.size) KiB. Cloning full history."
            Invoke-ReferenceGit clone @options $Url $partial
            # A GitHub estimate can understate the actual transfer near the cutoff.
            if ((Get-ReferencePackSize $partial) -ge $limit) {
                $temp = New-Item -ItemType Directory -Path "$PSScriptRoot/../.local-tmp/oversize-$(New-Guid)" -Force
                Write-Warning "Full pack reached 500 MB. Keeping it in $temp and trying depth 1."
                Move-Item -LiteralPath $partial -Destination $temp.FullName
            }
        }
        if (!(Test-Path -LiteralPath $partial)) {
            Write-Host "  GitHub reports $($metadata.size) KiB. Fetching selected sources at depth 1."
            Invoke-ReferenceGit clone @options --depth=1 $Url $partial
        }
    }

    Confirm-ReferenceOrigin $partial $Url
    $conflicts = @(Set-ReferenceSources $partial $Reference HEAD)
    Invoke-ReferenceGit -C $partial checkout --quiet

    $bytes = Get-ReferencePackSize $partial
    if ($bytes -ge $limit) {
        throw "Git packs total $bytes bytes. Left $partial for review."
    }
    Write-Host "  Downloaded $bytes bytes of Git packs."
    Rename-Item -LiteralPath $partial -NewName (Split-Path $Directory -Leaf)
    Export-ConflictingSources $Directory $conflicts
}

function Update-ReferenceClone($Directory, $Reference, $Url) {
    Confirm-ReferenceOrigin $Directory $Url
    $branch = git -C $Directory branch --show-current
    $upstream = git -C $Directory symbolic-ref --short refs/remotes/origin/HEAD
    if ("origin/$branch" -ne $upstream) {
        throw "Expected the default branch tracking $upstream"
    }
    if (git -C $Directory status --porcelain) {
        throw "Local changes in $Directory. Skipping update."
    }
    Invoke-ReferenceGit -C $Directory fetch --no-recurse-submodules origin $branch
    $incoming = git -C $Directory rev-parse FETCH_HEAD
    $conflicts = @(Set-ReferenceSources $Directory $Reference $incoming)
    Invoke-ReferenceGit -C $Directory merge --ff-only $incoming
    Export-ConflictingSources $Directory $conflicts
}

if (!$Only) {
    $Only = $references.Keys | Sort-Object
}
foreach ($name in $Only) {
    if (!$references.ContainsKey($name)) {
        throw "Unknown reference '$name'. Choose from $($references.Keys -join ', ')"
    }
}

$previousSmudge = $env:GIT_LFS_SKIP_SMUDGE
$failed = @()
try {
    $env:GIT_LFS_SKIP_SMUDGE = '1'
    foreach ($name in $Only) {
        Write-Host "[$name]"
        $reference = $references[$name]
        $url = "https://github.com/$($reference.Repository).git"
        $directory = Join-Path $root $name
        try {
            if (Test-Path -LiteralPath $directory) {
                Update-ReferenceClone $directory $reference $url
            } else {
                New-ReferenceClone $directory $reference $url
            }
        } catch {
            Write-Warning "$name failed. $_"
            $failed += $name
        }
    }
} finally {
    $env:GIT_LFS_SKIP_SMUDGE = $previousSmudge
}
if ($failed) {
    throw "Failed to sync $($failed -join ', ')"
}

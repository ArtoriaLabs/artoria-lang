param(
    [string] $Seed,
    [string] $OutputDirectory,
    [string] $Target
)

$ErrorActionPreference = 'Stop'
$work = Join-Path $PSScriptRoot ".local-tmp/bootstrap-$(New-Guid)"
$src = Join-Path $PSScriptRoot 'src'
$null = New-Item -ItemType Directory -Path $work

$runtime = Join-Path $src 'runtime'
if (!$Seed) {
    # v0.0.1 predates the bit intrinsics used in today's runtime. Use its
    # matching runtime for stage 1 only. Git archive reads the local history.
    if ($PSVersionTable.PSVersion -lt '7.4' -or !(Get-Command git -ErrorAction SilentlyContinue)) {
        throw 'Use PowerShell 7.4+ and Git, or pass -Seed with a release archive or compiler.'
    }
    # The original archive was added in v0.0.1. Locate it even in a
    # tagless clone and verify its contents before executing the seed.
    $tag = git -C $PSScriptRoot log -1 --format=%H --diff-filter=A -- bootstrap/windows-amd64.zip
    if (!$tag) {
        throw 'Missing v0.0.1 history. Pass -Seed with the Windows AMD64 release archive.'
    }
    $snapshot = Join-Path $work 'snapshot.zip'
    git -C $PSScriptRoot archive --format=zip $tag -- bootstrap/windows-amd64.zip src/runtime > $snapshot
    if ($LASTEXITCODE) {
        throw 'Could not extract the bootstrap snapshot.'
    }
    Expand-Archive -LiteralPath $snapshot -DestinationPath $work
    $runtime = Join-Path $work 'src/runtime'
    $Seed = Join-Path $work 'bootstrap/windows-amd64.zip'
    $expected = 'A449B36553A2E5CF2541990C5ECFE8224B50DDAD3539126407646D9B30DA588F'
} else {
    $expected = '65B27B9B90C54FFBDC94373C5AC5CDCCFAF7351CE6B912E74B7E4D29FC3B416E'
}

if ($Seed -like '*.zip') {
    if ((Get-FileHash -LiteralPath $Seed -Algorithm SHA256).Hash -ne $expected) {
        throw 'ATL seed archive failed SHA-256 verification'
    }
    Expand-Archive -LiteralPath $Seed -DestinationPath $work
    # The historical v0.0.1 archive predates the atl command name.
    $Seed = Join-Path $work 'atlc.exe'
}

function Invoke-AtlStage($Tool, $Arguments) {
    & $Tool @Arguments
    if ($LASTEXITCODE) {
        throw "ATL stage failed with exit code $LASTEXITCODE"
    }
}

$stage = Join-Path $work 'stage1.exe'
Invoke-AtlStage $Seed @('obj', "$src/compiler/seed.atl", "$work/compiler.o", "$src/stdlib")
Invoke-AtlStage $Seed @('obj', '-runtime', $runtime, "$work/runtime.o", "$src/stdlib")
Invoke-AtlStage $Seed @('link', "$work/compiler.o", "$work/runtime.o", $stage)
$options = @('bootstrap', '-stage2', '-timings')
if ($Target) {
    $options += '-target', $Target
} elseif (!$OutputDirectory) {
    $OutputDirectory = Join-Path $PSScriptRoot '.local-build/toolchain'
}
if ($OutputDirectory) {
    $options += '-o', $OutputDirectory
}
Invoke-AtlStage $stage ($options + $PSScriptRoot)

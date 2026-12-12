param(
    [string] $Seed,
    [string] $OutputDirectory = (Join-Path $PSScriptRoot '.local-build/toolchain')
)

$ErrorActionPreference = 'Stop'
$work = Join-Path $PSScriptRoot ".local-tmp/bootstrap-$(New-Guid)"
$src = Join-Path $PSScriptRoot 'src'
$null = New-Item -ItemType Directory -Path $work

# The snapshot only has to read the current sources and generate stage 1.
# All installed files come from source, using stage 1's own code generator.
if (!$Seed) {
    $archive = Join-Path $PSScriptRoot 'bootstrap/windows-amd64.zip'
    $expected = '65B27B9B90C54FFBDC94373C5AC5CDCCFAF7351CE6B912E74B7E4D29FC3B416E'
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $expected) {
        throw 'ATL bootstrap archive failed verification'
    }
    Expand-Archive -LiteralPath $archive -DestinationPath $work
    $Seed = Join-Path $work 'atlc.exe'
}

function Invoke-AtlStage($Tool, $Arguments) {
    & $Tool @Arguments
    if ($LASTEXITCODE) {
        throw "ATL stage failed with exit code $LASTEXITCODE"
    }
}

$stage = Join-Path $work 'stage1.exe'
Invoke-AtlStage $Seed @('obj', "$src/compiler", "$work/compiler.o", "$src/stdlib")
Invoke-AtlStage $Seed @('obj', '-runtime', "$src/runtime", "$work/runtime.o", "$src/stdlib")
Invoke-AtlStage $Seed @('link', "$work/compiler.o", "$work/runtime.o", $stage)
Invoke-AtlStage $stage @('bootstrap', '-timings', '-o', $OutputDirectory, $PSScriptRoot)

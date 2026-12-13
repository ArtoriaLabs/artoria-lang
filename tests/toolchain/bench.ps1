# Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
# SPDX-License-Identifier: MIT

# One input has all three entry modes. Its executables may be cached,
# but each benchmark invocation must run with the requested sample options.
$fixture = Join-Path $PSScriptRoot 'fixtures/runner_bench.atl'
$benchCache = Join-Path $work 'bench cache'
$columns = 'Case', 'Ops', 'Checksum', 'Nanoseconds', 'Allocations', 'Bytes'
$ordinary = & $tool run -cache $benchCache $fixture
if ($ordinary -ne 'program') {
    throw 'The normal entry point was replaced by the benchmark driver'
}
& $tool test -cache $benchCache $fixture
$rows = @(& $tool bench -cache $benchCache -mem -n 5 -count 2 -raw (Split-Path $fixture) |
    ConvertFrom-Csv -Delimiter "`t" -Header $columns)
$expected = @{
    buffers = @(5, 210, 10, 480)
    arithmetic = @(5, 105, 0, 0)
    list2 = @(2, 2, 1, 16)
    list3 = @(3, 3, 1, 24)
}
if ($rows.Count -ne 2 * $expected.Count) {
    throw "Unexpected benchmark results $($rows | Out-String)"
}
foreach ($name in $expected.Keys) {
    $cases = @($rows | Where-Object Case -eq $name)
    if ($cases.Count -ne 2) {
        throw "Expected two measurements for $name"
    }
    foreach ($row in $cases) {
        $actual = $row.Ops, $row.Checksum, $row.Allocations, $row.Bytes
        if ("$actual" -ne "$($expected[$name])" -or [long]$row.Nanoseconds -lt 0) {
            throw "Bad operation count, checksum or allocation measurement for $row"
        }
    }
}
$again = @(& $tool bench -cache $benchCache -mem -filter buffers -n 7 -raw $fixture |
    ConvertFrom-Csv -Delimiter "`t" -Header $columns)
if ($again.Count -ne 1 -or $again[0].Ops -ne 7 -or $again[0].Allocations -ne 14) {
    throw 'The cached benchmark did not collect fresh measurements'
}
$standalone = Join-Path $work 'benchmark.exe'
& $tool bench -cache $benchCache -c -o $standalone $fixture
$scaled = & $standalone -raw -filter arithmetic -time 2ms |
    ConvertFrom-Csv -Delimiter "`t" -Header $columns
if ($scaled.Case -ne 'arithmetic' -or [long]$scaled.Nanoseconds -lt 2000000 -or
    [long]$scaled.Checksum -ne 21 * [long]$scaled.Ops -or $scaled.Allocations) {
    throw "Invalid adaptive benchmark $scaled"
}
$PSNativeCommandUseErrorActionPreference = $false
foreach ($symbol in 'INTERRUPTED', 'FAILED') {
    $log = & $tool bench -cache $benchCache -D $symbol -filter $symbol.ToLowerInvariant() -n 3 $fixture 2>&1
    if ($LASTEXITCODE -ne 1 -or "$log" -notmatch 'finish loop|workload failed') {
        throw "Benchmark $symbol should have failed, got $log"
    }
}
$PSNativeCommandUseErrorActionPreference = $true
Write-Output 'Verified benchmark discovery, calibration, counters, cache isolation and failures'

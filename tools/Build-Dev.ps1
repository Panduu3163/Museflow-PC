<#
.SYNOPSIS
  Builds the development copy, "MuseFlow Dev", into bin\.

.DESCRIPTION
  It is built under a name and identifier of its own and keeps its data in its
  own folder, so that it shares nothing with a MuseFlow set up by the
  installer: not the library or settings, the saved keys, the lock that keeps
  one copy running, the window's place or the start-with-Windows entry.

.EXAMPLE
  .\tools\Build-Dev.ps1
#>
param(
    # Where the development copy keeps its library and settings. Without it,
    # MUSEFLOW_DEV_DATA, or else bin\dev-data.
    [string]$Data
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'Use-MuseFlowGoEnvironment.ps1')
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$configFile = Join-Path $root 'mygo.json'
$bin = Join-Path $root 'bin'
if (-not $Data) { $Data = $env:MUSEFLOW_DEV_DATA }
if (-not $Data) { $Data = Join-Path $bin 'dev-data' }

Push-Location -LiteralPath $root
# MyGo takes the app's name and identifier from mygo.json, so it holds the
# development copy's while this builds, and is put back after.
$release = [IO.File]::ReadAllBytes($configFile)
try {
    $config = Get-Content -Raw -LiteralPath $configFile | ConvertFrom-Json
    $config.name = 'MuseFlow Dev'
    $config.identifier = 'com.museflow.pc.dev'
    $config.out = 'dist/dev'
    [IO.File]::WriteAllText($configFile, ($config | ConvertTo-Json), (New-Object Text.UTF8Encoding $false))
    go tool mygo build -platform windows/amd64 -skip-installer
    if ($LASTEXITCODE -ne 0) { throw 'The build failed.' }
}
finally {
    [IO.File]::WriteAllBytes($configFile, $release)
    Pop-Location
}

$built = @(Get-ChildItem -LiteralPath (Join-Path $root 'dist\dev\windows-amd64') -Filter '*.exe')
if ($built.Count -ne 1) { throw "Expected one program in dist\dev\windows-amd64, found $($built.Count)." }
New-Item -ItemType Directory -Force $bin, $Data | Out-Null
$exe = Join-Path $bin $built[0].Name
Copy-Item -LiteralPath $built[0].FullName $exe
[IO.File]::WriteAllText((Join-Path $bin 'portable-data-dir.txt'), $Data, (New-Object Text.UTF8Encoding $false))
# A copy left in bin under the release's name would use the installed app's data.
$old = Join-Path $bin 'MuseFlow.exe'
if (Test-Path -LiteralPath $old) { Remove-Item -LiteralPath $old }
"$exe  (data in $Data)"

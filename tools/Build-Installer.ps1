<#
.SYNOPSIS
  Builds the Windows installer: MuseFlow with the programs it needs inside.

.DESCRIPTION
  Fills a new resources\windows-amd64 folder with FFmpeg, yt-dlp, Deno and the
  licences, has MyGo build the app with them, has NSIS make the setup program
  from tools\installer\museflow.nsi, and removes the folder again. Only the files named here go in, so nothing of this PC's
  MuseFlow (library, sign-in, settings, caches, folder names) travels with it:
  whoever installs it starts with a new app.

  The setup program is written to dist\windows-amd64.

.EXAMPLE
  .\tools\Build-Installer.ps1
#>
param(
    # An unpacked "shared" FFmpeg build, with bin, LICENSE and README.txt.
    # Without it, MUSEFLOW_FFMPEG.
    [string]$FFmpeg,
    # The folder of an unpacked NSIS that holds makensis.exe. Without it,
    # MUSEFLOW_NSIS.
    [string]$Nsis,
    [string]$YtDlp = (Join-Path $PSScriptRoot '..\bin\resolver\yt-dlp.exe'),
    [string]$Deno = (Join-Path $PSScriptRoot '..\bin\javascript\deno.exe')
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'Use-MuseFlowGoEnvironment.ps1')
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
if (-not $FFmpeg) { $FFmpeg = $env:MUSEFLOW_FFMPEG }
if (-not $Nsis) { $Nsis = $env:MUSEFLOW_NSIS }
if (-not $FFmpeg -or -not $Nsis) { throw 'Say where FFmpeg and NSIS are: -FFmpeg and -Nsis, or MUSEFLOW_FFMPEG and MUSEFLOW_NSIS.' }

foreach ($needed in "$FFmpeg\bin\ffmpeg.exe", "$FFmpeg\bin\ffprobe.exe", "$Nsis\makensis.exe", $YtDlp, $Deno) {
    if (-not (Test-Path -LiteralPath $needed)) { throw "Missing: $needed" }
}
$resources = Join-Path $root 'resources'
if (Test-Path -LiteralPath $resources) {
    throw "$resources is already there. The installer is built from a new one: move it away first."
}

Push-Location -LiteralPath $root
try {
    $stage = Join-Path $resources 'windows-amd64'
    $licences = Join-Path $stage 'licences'
    foreach ($folder in "$stage\resolver", "$stage\javascript", "$licences\ffmpeg", "$licences\fonts", "$licences\go") {
        New-Item -ItemType Directory -Force $folder | Out-Null
    }

    # ffplay is a player of its own, which MuseFlow does not use.
    Get-ChildItem -LiteralPath "$FFmpeg\bin" -File | Where-Object { $_.Name -ne 'ffplay.exe' } |
        Copy-Item -Destination $stage
    Copy-Item -LiteralPath $YtDlp "$stage\resolver\yt-dlp.exe"
    Copy-Item -LiteralPath $Deno "$stage\javascript\deno.exe"

    Copy-Item -LiteralPath "$root\LICENSE" "$licences\MuseFlow-LICENSE.txt"
    Copy-Item -LiteralPath "$root\THIRD_PARTY_NOTICES.md" $licences
    Copy-Item -LiteralPath "$PSScriptRoot\licences\PROGRAMS.txt" $licences
    Copy-Item -LiteralPath "$FFmpeg\LICENSE", "$FFmpeg\README.txt" "$licences\ffmpeg"
    Copy-Item -Path "$root\internal\assets\fonts\*.txt" -Destination "$licences\fonts"
    # The licence of every Go module that is compiled into the program.
    $modules = go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}{{end}}{{end}}' . | Sort-Object -Unique
    if ($LASTEXITCODE -ne 0) { throw 'Listing the Go modules failed.' }
    foreach ($module in $modules | Where-Object { $_ }) {
        $name, $dir = $module -split '\|', 2
        $texts = @(Get-ChildItem -LiteralPath $dir -File | Where-Object { $_.Name -match '^(LICEN[SC]E|UNLICENSE|COPYING|NOTICE)' })
        if (-not $texts) { throw "No licence text found for $name" }
        foreach ($text in $texts) {
            Copy-Item -LiteralPath $text.FullName (Join-Path "$licences\go" (($name -replace '/', '_') + '-' + $text.Name))
        }
    }

    # The build's folder holds only what is built, so it starts empty: whatever
    # is in it goes into the setup program.
    $built = Join-Path $root 'dist\windows-amd64'
    if (Test-Path -LiteralPath $built) { Remove-Item -LiteralPath $built -Recurse -Force }
    go tool mygo build -platform windows/amd64 -skip-installer
    if ($LASTEXITCODE -ne 0) { throw 'The build failed.' }

    # The uninstaller removes what it knows of, and nothing else in the folder.
    $unknown = Get-ChildItem -LiteralPath $built -Force | ForEach-Object Name |
        Where-Object { $_ -notmatch '^(MuseFlow\.exe|ffmpeg\.exe|ffprobe\.exe|javascript|licences|resolver|\.mygo-files|(av|sw).*\.dll)$' }
    if ($unknown) { throw "The uninstaller would leave behind: $($unknown -join ', '). Add it to tools\installer\museflow.nsi." }

    $config = Get-Content -Raw -LiteralPath "$root\mygo.json" | ConvertFrom-Json
    if ($config.identifier -ne 'com.museflow.pc') { throw 'mygo.json does not name the release: put it back before building the installer.' }
    $version = $config.version
    $setup = Join-Path $built "museflow-setup-$version-amd64.exe"
    & "$Nsis\makensis.exe" /V2 /INPUTCHARSET UTF8 "/DVERSION=$version" "/DSTAGE=$built" "/DOUTPUT=$setup" "$PSScriptRoot\installer\museflow.nsi"
    if ($LASTEXITCODE -ne 0) { throw 'Making the setup program failed.' }
}
finally {
    if (Test-Path -LiteralPath $resources) { Remove-Item -LiteralPath $resources -Recurse -Force }
    Pop-Location
}

Get-ChildItem -LiteralPath "$root\dist\windows-amd64" -Filter '*-setup-*.exe' |
    ForEach-Object { '{0}  ({1:N0} MB)' -f $_.FullName, ($_.Length / 1MB) }
"To publish it: a release on Museflow-PC tagged pc-v$version with this file and the Linux .deb, not marked as a pre-release."

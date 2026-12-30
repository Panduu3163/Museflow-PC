<#
.SYNOPSIS
  Installs MuseFlow for the current user, or removes it.

.DESCRIPTION
  Copies the built program to %LOCALAPPDATA%\Programs\MuseFlow and adds it to
  the Start menu. Nothing needs administrator rights. Removing it leaves your
  library, settings and sign-in in %APPDATA%\MuseFlow.

.EXAMPLE
  .\tools\Install-MuseFlow.ps1
.EXAMPLE
  .\tools\Install-MuseFlow.ps1 -DesktopShortcut
.EXAMPLE
  .\tools\Install-MuseFlow.ps1 -Uninstall
#>
param(
    [switch]$Uninstall,
    [switch]$DesktopShortcut,
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Programs\MuseFlow'),
    [string]$ShortcutDir = [Environment]::GetFolderPath('Programs'),
    [string]$DesktopDir = [Environment]::GetFolderPath('Desktop')
)

$ErrorActionPreference = 'Stop'
$program = Join-Path $InstallDir 'MuseFlow.exe'
$shortcuts = @((Join-Path $ShortcutDir 'MuseFlow.lnk'), (Join-Path $DesktopDir 'MuseFlow.lnk'))

# A running program cannot be replaced or removed.
$running = Get-Process MuseFlow -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $program }
if ($running) { throw 'Close MuseFlow first (also from the tray icon), then run this again.' }

if ($Uninstall) {
    foreach ($link in $shortcuts) {
        if (Test-Path $link) {
            # Only a shortcut that points at this installation.
            if ((New-Object -ComObject WScript.Shell).CreateShortcut($link).TargetPath -eq $program) { Remove-Item $link }
        }
    }
    if (Test-Path $program) { Remove-Item $program }
    if ((Test-Path $InstallDir) -and -not (Get-ChildItem $InstallDir -Force)) { Remove-Item $InstallDir }
    Write-Host 'MuseFlow was removed. Your library and settings are still in %APPDATA%\MuseFlow.'
    return
}

$built = Join-Path $PSScriptRoot '..\dist\windows-amd64\MuseFlow.exe'
if (-not (Test-Path $built)) { throw "Build it first: go tool mygo build -platform windows/amd64 -skip-installer" }

New-Item -ItemType Directory -Force $InstallDir | Out-Null
Copy-Item -Force $built $program

$shell = New-Object -ComObject WScript.Shell
$wanted = @($shortcuts[0])
if ($DesktopShortcut) { $wanted += $shortcuts[1] }
foreach ($link in $wanted) {
    New-Item -ItemType Directory -Force (Split-Path $link) | Out-Null
    $shortcut = $shell.CreateShortcut($link)
    $shortcut.TargetPath = $program
    $shortcut.WorkingDirectory = $InstallDir
    $shortcut.Description = 'MuseFlow music player'
    $shortcut.Save()
}

Write-Host "MuseFlow is installed. Open it from the Start menu."
if (-not (Get-Command ffmpeg -ErrorAction SilentlyContinue)) {
    Write-Warning 'ffmpeg was not found. MuseFlow needs ffmpeg and ffprobe to play music: winget install Gyan.FFmpeg'
}

# Builds the Linux packages on Windows into dist\linux-amd64, with the licences
# inside. Dot-source Use-MuseFlowGoEnvironment.ps1 first. "go tool mygo build"
# alone is enough to try the program, but leaves the licences out: release only
# what this script builds.
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
Set-Location -LiteralPath $root

# MyGo puts what is in resources\linux-amd64 beside the program. It is made for
# this build only.
$resources = Join-Path $root 'resources'
if (Test-Path -LiteralPath $resources) {
    throw "$resources is already there. The package is built from a new one: move it away first."
}

$goos = $env:GOOS
$goarch = $env:GOARCH
try {
    $licences = Join-Path $resources 'linux-amd64\licences'
    New-Item -ItemType Directory -Force "$licences\fonts", "$licences\go" | Out-Null
    Copy-Item -LiteralPath "$root\LICENSE" "$licences\MuseFlow-LICENSE.txt"
    Copy-Item -LiteralPath "$root\THIRD_PARTY_NOTICES.md" $licences
    Copy-Item -Path "$root\internal\assets\fonts\*.txt" -Destination "$licences\fonts"
    # Go's own, and that of every module compiled into the Linux program.
    Copy-Item -LiteralPath (Join-Path (go env GOROOT) 'LICENSE') "$licences\go\go-LICENSE"
    $env:GOOS = 'linux'
    $env:GOARCH = 'amd64'
    $modules = go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Dir}}{{end}}{{end}}' . | Sort-Object -Unique
    if ($LASTEXITCODE -ne 0) { throw 'Listing the Go modules failed.' }
    # "go tool" itself must run here, not be built for Linux.
    $env:GOOS = $goos
    $env:GOARCH = $goarch
    foreach ($module in $modules | Where-Object { $_ }) {
        $name, $dir = $module -split '\|', 2
        $texts = @(Get-ChildItem -LiteralPath $dir -File | Where-Object { $_.Name -match '^(LICEN[SC]E|UNLICENSE|COPYING|NOTICE)' })
        if (-not $texts) { throw "No licence text found for $name" }
        foreach ($text in $texts) {
            Copy-Item -LiteralPath $text.FullName (Join-Path "$licences\go" (($name -replace '/', '_') + '-' + $text.Name))
        }
    }

    go tool mygo build -platform linux/amd64
    if ($LASTEXITCODE -ne 0) { throw 'The build failed.' }
}
finally {
    $env:GOOS = $goos
    $env:GOARCH = $goarch
    if (Test-Path -LiteralPath $resources) { Remove-Item -LiteralPath $resources -Recurse -Force }
}

# Windows has no executable permission for the build to copy.
$packages = @(Get-ChildItem dist\linux-amd64 -File | Where-Object { $_.Name -like '*.deb' -or $_.Name -like '*.tar.gz' } |
    ForEach-Object { $_.FullName })
go run ./tools/fixmodes @packages
exit $LASTEXITCODE

# Process-only Go settings. Dot-source it; it changes no system settings. A PC
# that keeps its tools elsewhere says so in tools\local.ps1, which is not committed.
$local = Join-Path $PSScriptRoot 'local.ps1'
if (Test-Path -LiteralPath $local) { . $local }
$env:GOTOOLCHAIN = 'local'
$env:CGO_ENABLED = '0'

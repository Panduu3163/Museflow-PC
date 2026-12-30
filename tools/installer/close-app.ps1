# Quits the app running from the folder in MUSEFLOW_DIR, before its files are
# replaced or removed: its windows are asked to close and, after 10 s, what is
# still running is stopped. With MUSEFLOW_CHECK=1 it only says whether anything
# runs (exit code 2). Exit code 1: something did not stop.
# Taken from the installer of MyGo (MIT, Copyright (c) 2026 MyGo contributors).
$ErrorActionPreference = 'SilentlyContinue'
$dir = $env:MUSEFLOW_DIR.TrimEnd('\') + '\'
# Not the installer, which starts this.
$installer = (Get-CimInstance Win32_Process -Filter "ProcessId=$PID").ParentProcessId
function Get-AppProcess {
	@(Get-CimInstance Win32_Process | Where-Object {
		$_.ExecutablePath -and $_.ProcessId -ne $PID -and $_.ProcessId -ne $installer -and $_.ExecutablePath.StartsWith($dir, [StringComparison]::OrdinalIgnoreCase)
	} | ForEach-Object { Get-Process -Id $_.ProcessId })
}
$running = Get-AppProcess
if ($running.Count -eq 0) { exit 0 }
if ($env:MUSEFLOW_CHECK -eq '1') { exit 2 }
foreach ($p in $running) { [void]$p.CloseMainWindow() }
$deadline = (Get-Date).AddSeconds(10)
foreach ($p in $running) {
	$left = [int]($deadline - (Get-Date)).TotalMilliseconds
	if ($left -lt 0) { $left = 0 }
	[void]$p.WaitForExit($left)
}
$running = @(Get-AppProcess)
if ($running.Count -eq 0) { exit 0 }
$running | Stop-Process -Force
$deadline = (Get-Date).AddSeconds(10)
foreach ($p in $running) {
	$left = [int]($deadline - (Get-Date)).TotalMilliseconds
	if ($left -lt 0) { $left = 0 }
	[void]$p.WaitForExit($left)
}
if (@(Get-AppProcess).Count -gt 0) { exit 1 }
exit 0

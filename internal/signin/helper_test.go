package signin

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// startBrowser runs a windowless browser with DevTools on the profile.
func startBrowser(t *testing.T, browser, profile string) (wait func()) {
	t.Helper()
	_ = os.Remove(filepath.Join(profile, "DevToolsActivePort"))
	cmd := exec.Command(browser, append(profileArgs(profile), "--headless=new", "--remote-debugging-port=0", "about:blank")...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return func() {
		done := make(chan struct{})
		go func() { _ = cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}
}

// closeWindows asks the browser using the profile to close, the way its own
// close button does. Only processes started for this profile are touched.
func closeWindows(profile string) {
	script := `Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -like "*$env:PROFILE_DIR*" } | ForEach-Object { $p = Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue; if ($p -and $p.MainWindowHandle -ne 0) { [void]$p.CloseMainWindow() } }`
	cmd := exec.Command("powershell", "-NoProfile", "-Command", script)
	cmd.Env = append(os.Environ(), "PROFILE_DIR="+filepath.Base(profile))
	_ = cmd.Run()
}

package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// The words that differ between systems. Elsewhere than Windows the sign-in
// window is closed by the listener.
var (
	signInWaiting = "Sign in to Google in the window that opened. It closes by itself when you reach YouTube Music."
	signInAbout   = "Sign in for your own home screen, your library and your likes. A separate Edge or Chrome window opens: sign in there, and it closes when you are done. MuseFlow never sees your password; it keeps the YouTube session, encrypted, on this PC."
	networkNote   = "If Windows asks whether MuseFlow may use the network, allow it on private networks. Use this on networks you trust."
	defaultOutput = "Windows default"
	themeNote     = "System follows Windows. Pure black suits OLED screens."
	atLoginTitle  = "Open when Windows starts"
	refused       = "Windows did not accept that: "
	keyTaken      = "Another program already uses Ctrl + Shift + Space"
	welcomeSignIn = "Sign in to Google in the window that opened. Click here to cancel."
	updateByHand  = "This copy was not set up by the installer, so get the new one from GitHub."
)

// Started at login on Linux, the desktop names the autostart entry, which the
// desktop's portals cannot look up: the global key is then refused. Without the
// name the installed entry is used, as when started any other way.
func forgetLoginEntry() {
	if p := os.Getenv("GIO_LAUNCHED_DESKTOP_FILE"); filepath.Base(filepath.Dir(p)) == "autostart" {
		_ = os.Unsetenv("GIO_LAUNCHED_DESKTOP_FILE")
	}
}

// vaultProblem says why a secret could not be kept. Linux's keyring answers in
// terms of its own, which tell a person nothing.
func vaultProblem(err error) string {
	if runtime.GOOS != "windows" && strings.Contains(err.Error(), "secret service") {
		return "the system keyring is not set up or is locked"
	}
	return err.Error()
}

func init() {
	if runtime.GOOS == "windows" {
		return
	}
	signInWaiting = "Sign in to Google in the window that opened, then close it once you reach YouTube Music."
	signInAbout = "Sign in for your own home screen, your library and your likes. A separate Chrome, Edge, Brave or Chromium window opens: sign in there, then close it. MuseFlow never sees your password; it keeps the YouTube session, encrypted, on this PC."
	networkNote = "If this PC has a firewall on, let MuseFlow through it. Use this on networks you trust."
	defaultOutput = "System default"
	themeNote = "System follows the desktop. Pure black suits OLED screens."
	// The welcome picks its settings by title.
	at := slices.Index(welcomeChoices, atLoginTitle)
	atLoginTitle = "Open at login"
	if at >= 0 {
		welcomeChoices[at] = atLoginTitle
	}
	welcomeSignIn = "Sign in to Google in the window that opened, then close it. Click here to cancel."
	updateByHand = "Get the new .deb from GitHub and install it to update. Your music and settings stay."
	refused = "The system did not accept that: "
	keyTaken = "The desktop did not allow Ctrl + Shift + Space"
}

package signin

import (
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The browser is not attached to in any way, so the only sign that signing in
// is over is what Windows itself shows: the window's title.

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	getWindowText = user32.NewProc("GetWindowTextW")
	postMessage   = user32.NewProc("PostMessageW")

	// One callback serves every search; Windows allows only so many.
	listing  sync.Mutex
	wanted   uint32
	found    []windows.HWND
	callback = syscall.NewCallback(func(window windows.HWND, _ uintptr) uintptr {
		var owner uint32
		if _, err := windows.GetWindowThreadProcessId(window, &owner); err == nil && owner == wanted && windows.IsWindowVisible(window) {
			found = append(found, window)
		}
		return 1
	})
)

func windowsOf(process int) []windows.HWND {
	listing.Lock()
	defer listing.Unlock()
	wanted, found = uint32(process), nil
	_ = windows.EnumWindows(callback, nil)
	return found
}

func title(window windows.HWND) string {
	var text [256]uint16
	n, _, _ := getWindowText.Call(uintptr(window), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return windows.UTF16ToString(text[:min(int(n), len(text))])
}

// arrived reports whether a window of the process shows a page whose title
// starts with want.
func arrived(process int, want string) bool {
	for _, window := range windowsOf(process) {
		if strings.HasPrefix(title(window), want) {
			return true
		}
	}
	return false
}

// closeAll asks the process's windows to close, as their close buttons would.
func closeAll(process int) {
	const wmClose = 0x0010
	for _, window := range windowsOf(process) {
		postMessage.Call(uintptr(window), wmClose, 0, 0)
	}
}

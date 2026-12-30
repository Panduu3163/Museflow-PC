// Added for MuseFlow: see devices_windows.go. Elsewhere the system's own
// sound settings choose the output.

//go:build android || darwin || js || nintendosdk || playstation5

package oto

// Device is a place sound can be sent to.
type Device struct {
	ID, Name string
	Default  bool
}

// Devices lists nothing here.
func Devices() ([]Device, error) { return nil, nil }

// SetDevice does nothing here.
func SetDevice(string) {}

// CurrentDevice is not known here.
func CurrentDevice() string { return "" }

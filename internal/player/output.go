package player

import "github.com/ebitengine/oto/v3"

// Output is a place sound can be sent to.
type Output = oto.Device

// Outputs lists the sound outputs there are now. It lists none where the
// system chooses for itself.
func Outputs() ([]Output, error) { return oto.Devices() }

// SetOutput sends the sound to the output with this ID, or to the system's
// default when it is empty or not there.
func SetOutput(id string) { oto.SetDevice(id) }

// CurrentOutput is the ID being played to, or "" before anything has played.
func CurrentOutput() string { return oto.CurrentDevice() }

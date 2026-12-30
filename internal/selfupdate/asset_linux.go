package selfupdate

import "runtime"

// Linux is updated with the .deb of a release, named as the build writes it.
func init() {
	MuseFlow.Asset = func(version string) string { return "museflow_" + version + "_" + runtime.GOARCH + ".deb" }
}

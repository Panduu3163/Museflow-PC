//go:build !windows

package signin

// Elsewhere the user closes the window.
func arrived(int, string) bool { return false }

func closeAll(int) {}

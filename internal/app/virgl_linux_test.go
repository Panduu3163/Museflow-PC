//go:build linux && !android && (amd64 || arm64)

package app

import (
	"strings"
	"testing"
)

func TestTheBlurShaderIsCorrected(t *testing.T) {
	if !strings.Contains(glShaderSource, blurRowFixed) || strings.Contains(glShaderSource, blurRow) {
		t.Fatal("the toolkit's shader changed: see virgl_linux.go")
	}
}

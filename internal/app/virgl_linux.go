//go:build linux && !android && (amd64 || arm64)

package app

import (
	"strings"
	_ "unsafe" // for go:linkname
)

// The toolkit's OpenGL drawing picks between two subtractions in one line,
// which virgl, the graphics of virtual machines, gets wrong: whatever is
// blurred from a picture the app drew itself, such as the lyrics not being
// sung, comes out empty. Written in two steps it is the same sum and draws
// right everywhere. TestTheBlurShaderIsCorrected fails when a newer toolkit
// no longer has the line.
const (
	blurRow      = "int row = (uMode & 2) != 0 ? at.y - uShift.y : uShift.y - at.y;"
	blurRowFixed = "int row = at.y - uShift.y; if ((uMode & 2) == 0) row = -row;"
)

//go:linkname glShaderSource github.com/egoist/mygo/internal/gpu/gl.shaderSource
var glShaderSource string

func init() {
	glShaderSource = strings.Replace(glShaderSource, blurRow, blurRowFixed, 1)
}

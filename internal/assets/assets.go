// Package assets holds the fonts and images compiled into the app.
package assets

import "embed"

// Cards are the phone app's pictures for moods and genres.
//
//go:embed cards/*.webp
var Cards embed.FS

//go:embed fonts/PlusJakartaSans.ttf
var PlusJakartaSans []byte

//go:embed fonts/Anton.ttf
var Anton []byte

//go:embed images/museflow-icon.png
var IconPNG []byte

//go:embed images/museflow-mark.svg
var MarkSVG []byte

//go:embed images/developer.webp
var Developer []byte

// Changelog is what each version changed; its section for a version is also
// that release's notes on GitHub.
//
//go:embed changelog.md
var Changelog string

// Package desktop embeds the built desktop UI (desktop/dist, produced by
// `npm run build`) so the Wails app ships as one executable.
package desktop

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built UI with index.html at its root.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		// fs.Sub only fails on an invalid path literal, which "dist" is not.
		return dist
	}
	return sub
}

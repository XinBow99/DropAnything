// Package mobile embeds the built phone web app (mobile/dist, produced by
// `npm run build`) into the Go binary so the desktop app is a single file.
package mobile

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built web app with index.html at its root.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		// fs.Sub only fails on an invalid path literal, which "dist" is not.
		return dist
	}
	return sub
}

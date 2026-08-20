// Package webfs embeds the browser frontend so the single binary serves the
// page and the API from one process. Frontend source lives under web/ and is
// NOT counted toward the Go line/file gates.
package webfs

import (
	"embed"
	"io/fs"
)

//go:embed web/*
var content embed.FS

// FS returns the subtree web/ as an fs.FS. Wrap with http.FS at the call site
// to obtain an http.FileSystem for http.FileServer.
func FS() fs.FS {
	sub, err := fs.Sub(content, "web")
	if err != nil {
		// Should never fail: web/ is embedded at build time.
		return content
	}
	return sub
}

// Package web holds the frontend files that are built into the server.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var files embed.FS

// Static is the folder served at "/".
func Static() fs.FS {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err) // the folder is embedded at build time
	}
	return sub
}

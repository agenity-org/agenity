//go:build dashboard

// Package web holds the built dashboard, in a program that is built with the tag
// "dashboard". `npm run build` has to come first.
package web

import (
	"embed"
	"io/fs"
)

// "all:", or the folder _astro is left out. The pages are named once more so that
// nothing builds without them.
//
//go:embed all:dist dist/index.html dist/app/index.html
var dist embed.FS

// Dashboard is the built dashboard, or nil when the program holds none.
func Dashboard() fs.FS {
	built, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a valid name
	}
	return built
}

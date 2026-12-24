//go:build !dashboard

// Package web holds the built dashboard, in a program that is built with the tag
// "dashboard". This one is built without it, and without Node.
package web

import "io/fs"

// Dashboard is the built dashboard, or nil when the program holds none.
func Dashboard() fs.FS { return nil }

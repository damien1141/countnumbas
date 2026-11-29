package main

import "embed"

// distFS carries the built Preact bundle inside the binary, so the shipped
// artifact is a single file with no runtime asset directory to lose. The tree
// is produced by `bun run build` in web/ (see Makefile).
//
//go:embed all:dist
var distFS embed.FS

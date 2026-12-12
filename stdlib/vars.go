// Package stdlib holds the ATL source shipped in the bootstrap executable.
package stdlib

import "embed"

//go:embed *.atl
var Files embed.FS

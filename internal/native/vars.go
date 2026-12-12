// Package native embeds the Windows runtime in the bootstrap compiler.
package native

import "embed"

//go:embed runtime/*
var Files embed.FS

// Package runtime carries the ATL runtime sources in the Go seed compiler.
package runtime

import "embed"

//go:embed atl.mod *.atl */*.atl
var Files embed.FS

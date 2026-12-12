package amd64

import _ "embed"

//go:embed seed/platform.s
var Platform string

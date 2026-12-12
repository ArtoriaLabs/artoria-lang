package driver

import (
	"io"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
)

type Config struct {
	Options compiler.Options
	Defines []string
	Cache   string
	Force   bool
	Timings bool
	Log     io.Writer
}

type Artifact struct {
	Path       string
	Cached     bool
	TestMarker string
	Assembly   string
}

type toolchain struct {
	gcc      string
	cache    string
	runtime  string
	identity string
}

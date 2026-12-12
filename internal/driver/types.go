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
	TestMarker string
	Assembly   string
}

type toolchain struct {
	assembler string
	linker    string
	system    string
	cache     string
	runtime   string
	identity  string
}

type dependencies struct {
	Files     []string
	Digest    string
	CacheTest bool
}

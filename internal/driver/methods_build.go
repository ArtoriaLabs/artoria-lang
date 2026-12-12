package driver

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/ArtoriaLabs/artoria-lang/internal/amd64"
	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/project"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func (c Config) Build(entry, action string) (Artifact, error) {
	var a Artifact
	if c.Log == nil {
		c.Log = io.Discard
	}

	start := time.Now()
	mark := func(name string) {
		if c.Timings {
			fmt.Fprintf(c.Log, "%-14s %s\n", name, time.Since(start).Round(time.Microsecond))
			start = time.Now()
		}
	}
	defs := map[string]bool{
		"WINDOWS": true,
		"AMD64":   true,
		"DEBUG":   !c.Options.Release,
		"RELEASE": c.Options.Release,
		"TEST":    c.Options.Test,
	}
	for _, name := range c.Defines {
		if _, ok := defs[name]; ok || !syntax.ValidName(name) {
			return a, fmt.Errorf("reserved, invalid or duplicate build symbol %q", name)
		}
		defs[name] = true
	}
	input, err := project.Open(entry)
	if err != nil {
		return a, err
	}

	var tools *toolchain
	var key string
	if action != "check" && action != "asm" {
		tools, err = findTools(c.Cache)
		if err != nil {
			return a, err
		}

		key = buildKey(tools, input.Entry, c)
		mark("toolchain")
		if cached, ok := reuse(key, input); ok {
			mark("cache hit")
			return cached, nil
		}
	}

	g, err := input.Load(defs)
	if err != nil {
		return a, err
	}

	mark("load + parse")

	program, err := compiler.Compile(g, c.Options)
	if err != nil {
		return a, err
	}

	mark("analyze + IR")
	if action == "check" {
		return a, nil
	}

	cacheTest := c.Options.Test && !program.ExternalInput
	if tools != nil {
		a = artifact(key, g.Digest, cacheTest)
		if exists(a.Path) {
			remember(key, g, cacheTest)
			mark("cache hit")
			return a, nil
		}
	}

	asm := amd64.Assembly(program)
	mark("x64")
	if action == "asm" {
		a.Assembly = asm
		return a, nil
	}

	if err = tools.link(asm, a.Path, c.Options.Release, mark); err != nil {
		return a, err
	}

	remember(key, g, cacheTest)
	return a, nil
}

func (a Artifact) Execute(
	args []string,
	force bool,
	stdin io.Reader,
	stdout, stderr io.Writer,
) (int, bool, error) {
	if !force && a.TestMarker != "" && exists(a.TestMarker) {
		return 0, true, nil
	}

	if a.TestMarker != "" && force {
		if err := os.Remove(a.TestMarker); err != nil && !os.IsNotExist(err) {
			return 1, false, err
		}
	}

	cmd := exec.Command(a.Path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		if failed, ok := err.(*exec.ExitError); ok {
			return failed.ExitCode(), false, nil
		}

		return 1, false, err
	}

	if a.TestMarker != "" {
		if err := os.WriteFile(a.TestMarker, []byte("pass\n"), 0644); err != nil {
			return 1, false, err
		}
	}

	return 0, false, nil
}

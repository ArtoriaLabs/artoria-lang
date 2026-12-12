package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ArtoriaLabs/artoria-lang/internal/amd64"
	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/project"
	artoriaRuntime "github.com/ArtoriaLabs/artoria-lang/src/runtime"
)

func (tc *toolchain) assemble(source, object string, release bool) error {
	args := []string{"--64", "-o", object}
	if !release {
		args = append(args, "--gdwarf-4")
	}

	cmd := exec.Command(tc.assembler, args...)
	cmd.Stdin = strings.NewReader(source)
	if data, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("as: %w\n%s", err, data)
	}

	return nil
}

func (tc *toolchain) seedRuntime(dir string) error {
	input, err := project.Embedded(artoriaRuntime.Files)
	if err != nil {
		return err
	}

	graph, err := input.Load(map[string]bool{
		"WINDOWS": true,
		"AMD64":   true,
		"RELEASE": true,
	})
	if err != nil {
		return err
	}

	program, err := compiler.Compile(graph, compiler.Options{
		Release: true,
		Runtime: true,
	})
	if err != nil {
		return fmt.Errorf("building ATL runtime: %w", err)
	}

	object := filepath.Join(dir, "runtime.o")
	source := amd64.Assembly(program) + "\n" + amd64.Platform
	if err = tc.assemble(source, object, true); err != nil {
		return err
	}

	return publish(object, tc.runtime)
}

func (tc *toolchain) link(asm, dest string, release bool, mark func(string)) error {
	dir, err := os.MkdirTemp(tc.cache, "build-")
	if err != nil {
		return err
	}

	defer os.RemoveAll(dir)
	if !exists(tc.runtime) {
		if err = tc.seedRuntime(dir); err != nil {
			return err
		}

		mark("runtime")
	}

	object := filepath.Join(dir, "program.o")
	if err = tc.assemble(asm, object, release); err != nil {
		return err
	}

	mark("assemble")
	exe := filepath.Join(dir, "program.exe")
	args := []string{
		"-m", "i386pep", "--entry", "atl_entry", "--gc-sections",
		"--no-insert-timestamp", "--stack", "33554432", "-o", exe,
	}
	if release {
		args = append(args, "-s")
	}

	// The PE linker resolves imports directly from the target DLLs. No CRT
	// startup objects, SDK import libraries or C compiler are involved.
	args = append(
		args,
		object,
		tc.runtime,
		filepath.Join(tc.system, "kernel32.dll"),
		filepath.Join(tc.system, "bcrypt.dll"),
	)
	if data, err := exec.Command(tc.linker, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("ld: %w\n%s", err, data)
	}

	mark("link")
	return publish(exe, dest)
}

package driver_test

import (
	"bytes"
	"debug/pe"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/driver"
)

func write(t *testing.T, root, path, contents string) string {
	t.Helper()
	full := filepath.Join(root, path)
	if err := os.WriteFile(full, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}

	return full
}

func execute(t *testing.T, a driver.Artifact, success bool) string {
	t.Helper()
	var output bytes.Buffer
	code, _, err := a.Execute(nil, false, nil, &output, &output)
	if err != nil || (code == 0) != success {
		t.Fatalf("exit %d, error %v\n%s", code, err, output.String())
	}

	return output.String()
}

func TestNativePrograms(t *testing.T) {
	config := driver.Config{
		Cache: t.TempDir(),
		Options: compiler.Options{
			Test: true,
		},
	}
	cases, err := filepath.Glob("../../tests/*_test.atl")
	if err != nil || len(cases) == 0 {
		t.Fatal("no ATL suite", err)
	}
	for _, release := range []bool{false, true} {
		config.Options.Release = release
		for _, entry := range cases {
			a, err := config.Build(entry, "test")
			if err != nil {
				t.Fatal(err)
			}

			image, err := pe.Open(a.Path)
			if err != nil {
				t.Fatal(err)
			}

			if image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || image.Section(".text") == nil ||
				image.Section(".pdata") == nil {
				t.Fatal("expected a native x64 image with unwind metadata")
			}

			if release && len(image.Symbols) != 0 || !release && image.Section(".debug_line") == nil {
				t.Fatalf("unexpected debug information in %s", entry)
			}
			image.Close()
			execute(t, a, true)
		}
	}
}

func TestImportCyclesAndTestCache(t *testing.T) {
	root := t.TempDir()
	cfg := driver.Config{
		Cache: t.TempDir(),
		Options: compiler.Options{
			Test: true,
		},
	}
	write(t, root, "atl.mod", "module project")
	entry := write(t, root, "suite.atl", `from project.lib import read as answer
        func constant() int32 { return 42 }
        @test func check_answer() { assert(answer() == 42) }`)
	library := `from project.suite import constant
        func read() int32 { return constant() }`
	write(t, root, "lib.atl", library)
	run := func(success, cached bool) {
		t.Helper()
		a, err := cfg.Build(entry, "test")
		if err != nil {
			t.Fatal(err)
		}

		var output bytes.Buffer
		status, hit, err := a.Execute(nil, false, nil, &output, &output)
		if err != nil || (status == 0) != success || hit != cached {
			t.Fatalf("exit %d, cached %v, error %v\n%s", status, hit, err, output.String())
		}
	}
	run(true, false)
	run(true, true)
	// Change an imported file without changing its length or timestamps.
	lib := filepath.Join(root, "lib.atl")
	before, err := os.Stat(lib)
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, "lib.atl", strings.Replace(library, "constant()", "0         ", 1))
	if err := os.Chtimes(lib, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}

	run(false, false)
	run(false, false)
	write(
		t,
		root,
		"lib.atl",
		"from project.nested import value\nfunc read() int32 { return value() }",
	)
	write(t, root, "nested.atl", "func value() int32 { return 42 }")
	run(true, false)
	run(true, true)
	write(t, root, "nested.atl", "func value() int32 { return 43 }")
	run(false, false)
	write(t, root, "lib.atl", `func read() int32 { return os.arg_count().wrap_add(42) }`)
	run(true, false)
	run(true, false)
}

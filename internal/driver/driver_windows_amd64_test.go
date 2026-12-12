package driver_test

import (
	"bytes"
	"debug/pe"
	"os"
	"path/filepath"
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

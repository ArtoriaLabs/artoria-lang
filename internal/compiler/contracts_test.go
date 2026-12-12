package compiler_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/project"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// The negative programs must parse, so a grammar regression cannot masquerade
// as a successful safety check. The same contracts hold with optimization on.
func TestContracts(t *testing.T) {
	cases, err := filepath.Glob("testdata/rejected/*.atl")
	if err != nil || len(cases) == 0 {
		t.Fatal("negative corpus", err)
	}
	for _, path := range cases {
		t.Run(filepath.Base(path), func(t *testing.T) {
			source, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			file, err := syntax.Parse(path, string(source), nil)
			if err != nil {
				t.Fatal(err)
			}

			graph := &project.Graph{
				Entry: file,
				Files: []*syntax.File{file},
			}
			for _, release := range []bool{false, true} {
				_, err = compiler.Compile(graph, compiler.Options{
					Library: true,
					Release: release,
				})
				var d *syntax.Diagnostic
				if !errors.As(err, &d) || d.Line < 1 || d.Column < 1 {
					t.Fatalf("expected a located diagnostic, got %v", err)
				}
			}
		})
	}
}

func FuzzFrontend(f *testing.F) {
	f.Add("func main() Result { return_err f\"bad {3}\" }")
	f.Add("func f(a uint8) uint8 { if a == 255 { return 0 }; return a + 1 }")
	f.Add("struct T { var value int32 }")
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 1<<16 {
			t.Skip()
		}

		file, err := syntax.Parse("source.atl", source, nil)
		if err == nil {
			graph := &project.Graph{
				Entry: file,
				Files: []*syntax.File{file},
			}
			if len(file.Imports) == 0 {
				compiler.Compile(graph, compiler.Options{
					Library: true,
				})
			}
		}
	})
}

package driver_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/driver"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// Use the independent bootstrap implementations as each other's oracle.
// Token positions exercise the entire source corpus, including interpolation.
func TestATLFrontend(t *testing.T) {
	cfg := driver.Config{
		Cache: t.TempDir(),
		Options: compiler.Options{
			Release: true,
		},
	}
	a, err := cfg.Build("../../src/compiler/main.atl", "build")
	if err != nil {
		t.Fatal(err)
	}

	for _, pattern := range []string{
		"../../tests/*.atl",
		"../../stdlib/*.atl",
		"../../src/compiler/*.atl",
		"../../examples/*/*.atl",
	} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatal("corpus", pattern, err)
		}
		for _, file := range files {
			t.Run(
				filepath.Base(file),
				func(t *testing.T) {
					source, err := os.ReadFile(file)
					if err != nil {
						t.Fatal(err)
					}

					tokens, err := syntax.Tokenize(file, string(source), nil)
					if err != nil {
						t.Fatal(err)
					}

					var stdout, stderr bytes.Buffer
					status, err := a.Execute([]string{"tokens", file}, true, nil, &stdout, &stderr)
					if err != nil || status != 0 {
						t.Fatalf("exit %d, %v: %s", status, err, stderr.String())
					}
					for i, token := range tokens {
						var line, column, kind int
						_, err := fmt.Fscanln(&stdout, &line, &column, &kind)
						if err != nil || line != token.Line || column != token.Column ||
							kind != int(token.Kind) {
							t.Fatalf(
								"token %d (%q): expected %s kind %d, got %d:%d kind %d (%v)",
								i,
								token.Text,
								token.Pos,
								token.Kind,
								line,
								column,
								kind,
								err,
							)
						}
					}
					if stdout.Len() != 0 {
						t.Fatalf("extra tokens after EOF: %s", stdout.String())
					}
				},
			)
		}
	}
}

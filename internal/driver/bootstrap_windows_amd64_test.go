package driver_test

import (
	"bytes"
	"debug/pe"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/driver"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

func standalone(t *testing.T, cfg driver.Config) string {
	t.Helper()
	dir := t.TempDir()
	stage, err := cfg.Bootstrap("../..", dir)
	if err != nil {
		t.Fatal(err)
	}

	// A native distribution must rebuild its own compiler and runtime
	// with no Go installation, assembler or linker on PATH.
	dest := filepath.Join(t.TempDir(), "ATL 工具")
	bootstrap := exec.Command(stage, "bootstrap", "-o", dest, "../..")
	bootstrap.Env = append(os.Environ(), "PATH=")
	if output, err := bootstrap.CombinedOutput(); err != nil {
		t.Fatalf("native bootstrap failed: %v\n%s", err, output)
	}

	next := filepath.Join(dest, "atlc 计数.exe")
	cmd := exec.Command(
		filepath.Join(dest, "atlc.exe"),
		"build",
		"-cache",
		t.TempDir(),
		"../../src/compiler",
		next,
	)
	cmd.Env = append(os.Environ(), "PATH=")
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("standalone rebuild failed: %v\n%s", err, log)
	}

	first, err := os.ReadFile(stage)
	if err != nil {
		t.Fatal(err)
	}

	second, err := os.ReadFile(next)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(first, second) {
		t.Fatal("independent rebuild differs from the bootstrap executable")
	}

	image, err := pe.Open(next)
	if err != nil {
		t.Fatal(err)
	}

	defer image.Close()
	checkImports(t, image)
	return next
}

func runStandalone(t *testing.T, tool string, args ...string) string {
	t.Helper()
	output, err := exec.Command(tool, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("atlc %v: %v\n%s", args, err, output)
	}

	return string(output)
}

func TestBootstrap(t *testing.T) {
	cfg := driver.Config{
		Cache: t.TempDir(),
		Options: compiler.Options{
			Release: true,
		},
	}
	tool := standalone(t, cfg)
	cache := t.TempDir()
	t.Run("debugger", func(t *testing.T) {
		standaloneDebug(t, tool)
	})
	t.Run("cache", func(t *testing.T) {
		standaloneCache(t, tool)
	})
	rejected, err := filepath.Glob("../compiler/testdata/rejected/*.atl")
	if err != nil || len(rejected) == 0 {
		t.Fatal("negative corpus", err)
	}
	for _, path := range rejected {
		t.Run(
			filepath.Base(path),
			func(t *testing.T) {
				cmd := exec.Command(tool, "check", path)
				output, err := cmd.CombinedOutput()
				if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 ||
					!bytes.Contains(output, []byte(filepath.Base(path)+":")) {
					t.Fatalf("expected a located rejection, got %v\n%s", err, output)
				}
			},
		)
	}

	for _, pattern := range []string{"../../tests/*_test.atl", "../../examples/*/main.atl"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatal("corpus", pattern, err)
		}
		for _, path := range files {
			t.Run(path, func(t *testing.T) {
				action := "run"
				cfg.Options.Test = filepath.Base(path) != "main.atl"
				if cfg.Options.Test {
					action = "test"
				}

				a, err := cfg.Build(path, action)
				if err != nil {
					t.Fatal(err)
				}

				want := execute(t, a, true)
				if got := runStandalone(t, tool, action, "-cache", cache, path); got != want {
					t.Fatalf("native output differs\nGo: %q\nATL: %q", want, got)
				}
			})
		}
	}
}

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

	for _, root := range []string{"tests", "stdlib", "src/compiler", "src/runtime", "examples"} {
		var files []string
		err := filepath.WalkDir(
			filepath.Join("../..", root),
			func(path string, entry fs.DirEntry, err error) error {
				if err == nil && !entry.IsDir() && filepath.Ext(path) == ".atl" {
					files = append(files, path)
				}

				return err
			},
		)
		if err != nil || len(files) == 0 {
			t.Fatal("corpus", root, err)
		}
		for _, file := range files {
			t.Run(
				file,
				func(t *testing.T) {
					source, err := os.ReadFile(file)
					if err != nil {
						t.Fatal(err)
					}

					tokens, err := syntax.Tokenize(file, string(source), map[string]bool{
						"WINDOWS": true,
						"AMD64":   true,
						"RELEASE": true,
					})
					if err != nil {
						t.Fatal(err)
					}

					var stdout, stderr bytes.Buffer
					status, _, err := a.Execute(
						[]string{"tokens", file},
						true,
						nil,
						&stdout,
						&stderr,
					)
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

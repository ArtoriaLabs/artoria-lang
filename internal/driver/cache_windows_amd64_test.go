package driver_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/driver"
)

func TestImportCyclesAndTestCache(t *testing.T) {
	cfg := driver.Config{
		Cache: t.TempDir(),
		Options: compiler.Options{
			Test: true,
		},
	}
	cacheContract(t, func(entry string, force, define bool) (bool, bool) {
		t.Helper()
		cfg.Defines = nil
		if define {
			cfg.Defines = []string{"ALTERNATIVE"}
		}

		a, err := cfg.Build(entry, "test")
		if err != nil {
			t.Fatal(err)
		}

		var output bytes.Buffer
		status, hit, err := a.Execute(nil, force, nil, &output, &output)
		if err != nil {
			t.Fatal(err)
		}

		return status == 0, hit
	})
}

func standaloneCache(t *testing.T, tool string) {
	cache := filepath.Join(t.TempDir(), "cache 计数")
	cacheContract(
		t,
		func(entry string, force, define bool) (bool, bool) {
			t.Helper()
			args := []string{"test", "-cache", cache}
			if force {
				args = append(args, "-force")
			}

			if define {
				args = append(args, "-D", "ALTERNATIVE")
			}

			cmd := exec.Command(tool, append(args, entry)...)
			output, err := cmd.CombinedOutput()
			if err != nil &&
				(cmd.ProcessState == nil || !bytes.Contains(output, []byte("test check_answer"))) {
				t.Fatalf("expected to reach test body: %v\n%s", err, output)
			}

			return err == nil, bytes.Contains(output, []byte("(cached)"))
		},
	)
}

// The very same project mutations must invalidate both implementations.
// An unused OS call tests reachability. The final inline call tests effect
// propagation through optimization.
func cacheContract(t *testing.T, execute func(string, bool, bool) (bool, bool)) {
	t.Helper()
	root := t.TempDir()
	write(t, root, "atl.mod", "// cycle\nmodule project")
	entry := write(t, root, "suite.atl", `from project.lib import (
    read as answer,
)

func constant() int32 {
    return 42
}

func unused() int32 {
    return os.arg_count()
}

#ifdef TEST
@test
func check_answer() {
    assert(answer() == 42)
}
#endif
#ifdef ALTERNATIVE
@test
func other() {
    assert(false)
}
#endif
#ifdef INACTIVE
#ifdef WINDOWS
    unreachable, even during lexing: "
#endif
#endif
`)
	library := `from project.suite import constant
func read() int32 {
    return constant()
}
`
	write(t, root, "lib.atl", library)
	run := func(success, cached bool) {
		t.Helper()
		ok, hit := execute(entry, false, false)
		if ok != success || hit != cached {
			t.Fatalf(
				"expected success=%v cached=%v, got success=%v cached=%v",
				success,
				cached,
				ok,
				hit,
			)
		}
	}
	run(true, false)
	run(true, true)
	if ok, hit := execute(entry, true, false); !ok || hit {
		t.Fatal("forced run skipped or failed")
	}

	if ok, hit := execute(entry, false, true); ok || hit {
		t.Fatal("build symbol failed to select a different suite")
	}
	run(true, true)
	// Change an import without changing its length or modification time.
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
	write(t, root, "lib.atl", "@inline func read() int32 { return os.arg_count().wrap_add(42) }")
	run(true, false)
	run(true, false)
	// An otherwise deterministic test can observe external state during cleanup.
	write(t, root, "lib.atl", `func audit() {
    _ = os.monotonic_ns()
}
func read() int32 {
    defer audit()
    return 42
}
`)
	run(true, false)
	run(true, false)

	// A manifest-only change in a dependency can redirect a transitive
	// import. The first target imports the entry module, closing the cycle.
	for _, folder := range []string{"shared 计数", "v1", "v2"} {
		if err := os.Mkdir(filepath.Join(root, folder), 0755); err != nil {
			t.Fatal(err)
		}
	}

	write(t, root, "atl.mod", "module project\nrequire \"./shared 计数\" as api")
	write(t, root, "lib.atl", `from api.client import query
func read() int32 {
    return query()
}
`)
	requirement := "module library\nrequire ../v1 as api"
	manifest := write(t, root, "shared 计数/atl.mod", requirement)
	write(t, root, "shared 计数/client.atl", `from api.data import value
func query() int32 {
    return value()
}
`)
	write(t, root, "v1/atl.mod", "module data\nrequire ../ as app")
	write(t, root, "v1/data.atl", `from app.suite import constant
func value() int32 {
    return constant()
}
`)
	write(t, root, "v2/atl.mod", "module data")
	write(t, root, "v2/data.atl", "func value() int32 { return 41 }")
	run(true, false)
	run(true, true)
	before, err = os.Stat(manifest)
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, "shared 计数/atl.mod", strings.Replace(requirement, "v1", "v2", 1))
	if err := os.Chtimes(manifest, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}

	run(false, false)
	write(t, root, "v2/data.atl", "func value() int32 { return 42 }")
	run(true, false)
	run(true, true)
}

package driver_test

import (
	"bytes"
	"debug/dwarf"
	"debug/pe"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Exercise both native build routes, then let an independent DWARF reader
// map executable addresses back to the original functions and source file.
func standaloneDebug(t *testing.T, tool string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", "")
	input := "../../examples/numbers"
	direct := filepath.Join(dir, "direct.exe")
	object := filepath.Join(dir, "program.o")
	linked := filepath.Join(dir, "linked.exe")
	runStandalone(t, tool, "build", "-debug", "-cache", dir, input, direct)
	runStandalone(t, tool, "obj", "-debug", input, object)
	runStandalone(t, tool, "link", object, filepath.Join(filepath.Dir(tool), "runtime.o"), linked)
	a, err := os.ReadFile(direct)
	if err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(linked)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("object round-trip changed the image", err)
	}

	image, err := pe.Open(linked)
	if err != nil {
		t.Fatal(err)
	}

	defer image.Close()
	checkImports(t, image)
	data, err := image.DWARF()
	if err != nil {
		t.Fatal(err)
	}

	reader := data.Reader()
	unit, err := reader.Next()
	if err != nil || unit == nil || unit.Tag != dwarf.TagCompileUnit {
		t.Fatal("missing compilation unit", err)
	}

	lines, err := data.LineReader(unit)
	if err != nil || lines == nil {
		t.Fatal("missing line table", err)
	}

	section := image.Section(".text")
	start := image.OptionalHeader.(*pe.OptionalHeader64).ImageBase + uint64(section.VirtualAddress)
	end := start + uint64(section.VirtualSize)
	var addresses []uint64
	var row dwarf.LineEntry
	for {
		err = lines.Next(&row)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		if row.EndSequence {
			continue
		}

		if row.Address < start || row.Address >= end || row.File == nil || row.Line <= 0 ||
			filepath.Base(row.File.Name) != "main.atl" {
			t.Fatalf("invalid source location %+v", row)
		}

		addresses = append(addresses, row.Address)
	}

	var functions int
	for {
		entry, err := reader.Next()
		if err != nil {
			t.Fatal(err)
		}

		if entry == nil {
			break
		}

		if entry.Tag != dwarf.TagSubprogram {
			continue
		}

		ranges, err := data.Ranges(entry)
		if err != nil || len(ranges) == 0 || ranges[0][0] < start || ranges[0][1] > end {
			t.Fatalf("invalid function range: %v %v", ranges, err)
		}

		i, _ := slices.BinarySearch(addresses, ranges[0][0])
		if i >= len(addresses) || addresses[i] >= ranges[0][1] {
			t.Fatalf("missing line information for %s", entry.Val(dwarf.AttrName))
		}
		functions++
	}
	if functions < 2 {
		t.Fatal("missing caller or callee symbols")
	}
}

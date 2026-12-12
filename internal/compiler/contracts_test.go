package compiler_test

import (
	"errors"
	"testing"

	"github.com/ArtoriaLabs/artoria-lang/internal/compiler"
	"github.com/ArtoriaLabs/artoria-lang/internal/project"
	"github.com/ArtoriaLabs/artoria-lang/internal/syntax"
)

// The negative programs must parse, so a grammar regression cannot masquerade
// as a successful safety check. The same contracts hold with optimization on.
func TestContracts(t *testing.T) {
	cases := map[string]string{
		"retained dependency across move": `class View {
			@readonly @borrow var text string
			@depends(input) func new(input string) { this.text = input }
		}
		func f() Result {
			text := f"abc"
			result := View.new(text)
			if result.is_error() {
				text.destroy()
				result.ignore_error()
				return
			}
			view := move(result.value)
			text.destroy()
			view.destroy()
		}`,
		"constructor failure with live field": `class Store {
			var bytes List<uint8>
			func new() Result {
				this.bytes = List<uint8>.new().return_err()
				return_err "stop"
			}
			func destroy() { this.bytes.destroy() }
		}`,
		"transitive allocation": `func format(n int32) { s := f"{n}"; s.destroy() }
		func through(n int32) { format(n) }
		@noheap func f() { through(42) }`,
		"early exit with a live owner": `func f(a int32) Result {
            name := f"item {a}"
            a.try_add(1).return_err()
            name.destroy()
        }`,
		"conflicting aliases": `func write(@borrow_mut x int32, @borrow y int32) { x = y }
        func f() { n := 1; write(n, n) }`,
		"stale range after mutation": `func bump(@borrow_mut x uint8) { x = 255 }
        func f(x uint8) uint8 {
            if x < 255 {
                bump(x)
                return x + 1
            }
            return 0
        }`,
		"stale loop proof": `func f() {
            var x uint8 = 0
            for n in 0..512 { x = x + 1 }
        }`,
		"result payload without proof": `func f(n int32) int32 {
            result := n.try_add(1)
            return result.value
        }`,
		"borrow across growth": `func f() Result {
            xs := List<int32>.new().return_err()
            defer xs.destroy()
            view := xs.view()
            xs.append(3).return_err()
            println(view.len)
        }`,
		"owner consumed twice": `func f() {
            message := f"text"
            defer message.destroy()
            other := move(message)
            other.destroy()
        }`,
		"borrowed local escapes": `func f() Result<@borrow string> {
            text := f"abc"
            defer text.destroy()
            return text.slice(0, 1)
        }`,
		"temporary via call": `func echo(s string) @borrow(s) string { return s }
        func f() { dangling := echo(f"abc"); println(dangling) }`,
		"readonly field alias": `struct P { var x int32 }
        func f(@borrow p P) { @borrow_mut q := p; q.x = 0 }`,
		"integer default width": `func f() { number := 2147483648 }`,
		"incompatible branch ownership": `func f(flag bool) {
            x := f"value"
            if flag { x.destroy() }
            x.destroy()
        }`,
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			file, err := syntax.Parse("example.atl", source, nil)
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

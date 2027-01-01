# Compile-time stack safety

Native ATL builds verify stack use automatically, including debug builds,
tests and benchmarks. `atl check` also verifies native frames on built-in
targets. Ordinary code needs no stack annotations. A successful proof
bounds the bytes live at one time on **each** stack. It says nothing about
total work, heap use or the number of concurrent threads.

## Inspect a build

Run from the repository root, or substitute your own entry file. Match
the target, optimization level, defines and test mode of the failing build.

```text
atl stack-report -calls -debug -o stack.txt examples/numbers
atl test tests/toolchain/fixtures/stacks_test.atl
atl stack-report -test -verify-stack tests/collections/order_test.atl
atl stack-report -target linux-arm64 -O2 src/compiler
atl check -all src/stdlib
```

- `stack-report` can show unresolved paths for diagnosis. `-verify-stack`
  makes that command fail on an unproved root too. A declared `@stack_limit`
  or an executable's `stack_size` is enforced even when inspecting it.
- `-test`, `-bench` and `-lib` select the corresponding entry points.
  `-all` inspects a module. A body marked `requires caller binding` still
  needs a concrete callback or implementation. Check the consuming program
  to verify the complete path.
- Start with the failing root, then follow `via #` references. `-calls`
  includes the individual edges. `entry` covers entry glue. A procedure's
  `frame` is the storage it retains across calls. `peak` includes its own
  maximum and the deepest nested path. A root's peak already includes
  `entry`. Sequential calls can reuse space, so adding every frame in the
  listing overestimates the requirement.

## Recursion

```atl
from std.contracts import requires, stack_limit

@requires(remaining <= 24)
@stack_limit(8192) @pure
func odd(remaining usize) bool {
	if remaining == 0 {
		return false
	}
	return !odd(remaining - 1)
}

@pure
func main() int32 => odd(17) ? 0 : 1
```

The caller proves `remaining <= 24`. The zero check makes subtraction safe
and every recursive call decreases the value. At most 24 calls can be
pending under the first invocation. With a 64-byte frame this example
needs 25 × 64 = 1,600 bytes for `odd`, plus its caller and entry code.
`@stack_limit(8192)` checks the result of the proof. Removing the
attribute leaves the recursion check in place.

The compiler groups mutually recursive calls, including calls through
function values, interfaces and overrides. It tracks ranges from callers,
guards, contracts and changes to arguments or fields. A decreasing interval
or a shrinking slice can establish a bound too. When one measure stays
unchanged on some calls, the remaining cycles need their own proof. The
report gives the number of dimensions, outer step bound and retained
bytes per step. An independent limit covering every frame-retaining step
can tighten the combined bound.

An eligible tail call can reuse the frame. The verifier accounts for
the generated code and still requires progress around a recursive cycle.
`return f(n)` inside `f` fails even if the frame could be reused.
Deferred calls, destruction and work after the call can keep a frame live.
Inlining and frame layout can change the result across builds.

## Limits and trust

- Import `stack_limit` from `std.contracts`. A positive constant in bytes
  on an ATL function or method bounds its entire nested call path. An
  override inherits the promise and may tighten it. A limit on a callable
  constrains each implementation assigned to it, even when stored for later.
  Use a named callable. `type Lookup = ...` is a transparent alias and
  cannot introduce a limit.

```atl
from std.contracts import stack_limit

@stack_limit(4096) @pure
type Lookup func(index usize) byte
```

- A binding author supplies `@stack_limit` for a native implementation
  outside the proof. The report marks these assumptions `[trusted @extern]`.
  Include everything the external function may call, including re-entry
  into ATL. The compiler accounts for its own ABI adapters separately.
  Direct kernel syscall stubs have known costs. An underestimated external
  contract can invalidate the guarantee. A measured high-water mark alone
  cannot establish a maximum.
- On hosted targets, ATL sizes the main stack from the largest program
  entry peak. Optional `stack_size 262144` in the entry `atl.mod` imposes
  a 256 KiB ceiling. Loader space, guard allowances and rounding are
  separate. Linux and Android switch to reserved image storage at entry.
  Windows and macOS use the executable's stack reservation.
- [Firmware](firmware.md) requires an explicit capacity. A custom machine
  code emitter is responsible for its own frame and stack checks.
  [Native threads](../language-design/concurrency.md) have independent
  callback bounds. An external caller of an exported function must provide
  enough stack for its reported peak.

## Resolving E3306

1. For an unproved cycle, follow the reported edges. Check every branch,
   including retries, callbacks and cleanup. A finite input can still be
   too large for the target stack.
2. Express a real input limit using a guard or `@requires`. For a recursive
   parser, reject excessive nesting **before** descending, pass the
   increased level on every path and propagate the failure. For arbitrary
   graph depth, use an explicit worklist. A larger byte limit cannot prove
   that a cycle makes progress.
3. For a missing implementation, bind the callback or provide a justified
   external contract. For a proven peak over budget, inspect the deepest
   path for large local arrays and retained frames before changing the
   budget. Address-space and image limits still apply.

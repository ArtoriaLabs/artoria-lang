# External calls and object libraries

A binding declares the ABI that the author has checked against the
provider. Calls require `unsafe`, including calls registered with `defer`.
Use a normal ATL function to check errors and expose a safe interface.

Mark an ATL function `@unsafe` when callers must guarantee something
its signature cannot express, such as the writable extent of an address.
Document that obligation. Calls and deferred calls need an `unsafe` block.
The body still needs its own `unsafe` blocks for raw operations. Interfaces
and overrides must agree on the attribute. Safe function values and thread
entry points cannot transport that obligation.

```atl
#platform OS_WINDOWS

from std.contracts import stack_limit

@stack_limit(65536)
@private @thread_safe @no_heap @extern(kernel32, "QueryPerformanceCounter")
func counter(@borrow_mut value int64) int32
```

For `@extern`, the binding author is responsible for the
[stack contract](stack.md#limits-and-trust). The example budgets below
are assumptions. Check them for the actual implementation and target.
The following declarations use the same `stack_limit` import. Direct
`@extern(syscall)` stubs have compiler-known stack costs.

Pass scalar values or explicit borrows of plain data. Return a scalar or
void. The binding must keep borrowed storage valid and respect write access.
The optional second argument names the imported symbol.

- Windows accepts a DLL name without its extension or a quoted filename.
  The example passes a pointer to an eight-byte output slot.
- macOS accepts `libSystem`.
- Linux accepts a quoted shared library filename. ATL emits a glibc
  interpreter and load-time bindings only when the program imports a
  shared library. Provide the corresponding libraries on the target.
- Android uses `/system/bin/linker64`. Use Bionic library names such
  as `@extern("libc.so", "getpid")`.
- On Linux and Android, `@extern(syscall)` takes a `uint64` call number followed by three
  or six machine words or borrows and returns the raw `int64` kernel result.
  Call numbers and memory layouts depend on the target.

```atl
@stack_limit(65536)
@extern("libm.so.6", "frexp")
func split(x float64, @borrow_mut exponent int32) float64
```

Declare every C variadic argument with its promoted type. For example,
macOS ARM64 places `mode` on the stack for this binding.

```atl
@stack_limit(262144)
@extern(libSystem)
func open(path uint64, flags int32, @vararg mode int32) int32
```

The binding has a fixed argument count. For a different call shape,
declare another ATL name with the same external symbol.

`@extern(indirect)` takes a function address as its first argument. The
remaining arguments use the target's native ABI, including floating-point
and variadic arguments. The address must be live and its
signature must match the declaration. For example, Linux can call a clock
function in the kernel-provided vDSO without a C library.

```atl
@stack_limit(65536)
@private @thread_safe @no_heap @extern(indirect)
func vdso(address, id uint64, @borrow_mut time Timespec) int32
```

External calls may allocate and are excluded from workers by default.
The author of an external declaration can guarantee `@no_heap` or
`@thread_safe` independently. External functions cannot promise `@pure`.
ATL bodies retain transitive effect checks. A `@thread_safe` body takes
responsibility for synchronization and lifetimes inside its unsafe memory
operations. This does not authorize unmarked external calls, unchecked
callbacks, mutable globals or unsynchronized writes.

## Separate ATL objects

```text
atl obj -lib -o rate.o rate.atl
atl obj -lib -o account.o account.atl
atl obj -o app.o main.atl
atl link app.o account.o rate.o app
```

A library roots its entry file's `@export` functions. Declare the same
name and signature with bare `@extern` in each consumer. Set a matching
`@stack_limit` on the export and its declaration. ATL verifies the export's
body when building the provider and trusts the declaration when compiling
the consumer. Both sides use
ATL's calling convention, which also accepts plain aggregates and borrowed
strings as arguments. Build all objects for the same target. Libraries
cannot require runtime initialization of globals. The linker checks missing
and duplicate definitions. It does not infer parameter types from symbols.

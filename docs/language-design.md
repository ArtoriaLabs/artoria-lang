# Artoria language design

Working design: requirements below are agreed direction; items marked open or
proposed still need a decision. Examples describe syntax, not complete programs.

## Purpose

- A personal, strongly typed native language combining useful parts of Go and C#.
- Add features for actual project needs. Avoid legacy features and speculative
  generality; improve heavily used features instead.
- Fast development builds and fast generated programs are both priorities.
- First target: Windows. Later: Linux, using the available VM, then Android.
  Embedded systems are also a future target; no board/CPU is selected yet.
- Source extension: `.atl`. Compiler command: `atl`.

Intended projects:

| Project | Local source | Motivation |
| --- | --- | --- |
| WGodot | `E:\woto\programming\cpp\wgodot` | Own Godot fork; C++ build times impede iteration, including after gd2cpp improved GDScript execution. |
| freqtrade | `D:\aliwoto\programming\py\crypto\freqtrade` | Rewrite a growing Python codebase; work on `master_strategy.py` stalled despite using NumPy/pandas. |
| Other backends | Various | Use Artoria for everyday project development. |

## Compiler and runtime

- Bootstrap compiler, including lexer/parser/analyzer, written in Go. Eventually
  rewrite the compiler in Artoria.
- Own native code generator; no LLVM backend. Linker strategy and first CPU
  architecture remain open.
- Explicit source hints for optimization decisions such as inlining and likely
  branches. Avoid expensive optimization discovery. Exact syntax, hint guarantees,
  and the boundary between routine code generation and opt-in optimization are open.
- Humans and AI agents choose among supported storage/optimization/ownership modes.
  The compiler/analyzer enforces the selected rules across the codebase; annotations
  are not permission to trust unchecked claims. Keep semantic requirements distinct
  from performance hints, whose benefit depends on the workload.
- Go-inspired runtime/library facilities, adapted to native manual memory
  management. No managed execution environment or garbage collector in Artoria
  programs. The bootstrap compiler being written in Go is a separate concern.
- No reflection in the project or language; no C++-style RTTI. Adapt useful Go
  library designs using generics and explicit types instead of reflection.
- Low-level `unsafe` facilities can be introduced when needed.

## Types and memory

- Classes are heap allocated, with one parent class plus interfaces, like C#.
- Structs are inline values: locals use stack/register storage, fields live inside
  their containing object, array elements live inside array storage, and globals
  use static storage. Separate heap allocation is explicit; its spelling is open.
- Storage and ownership are separate: a stack-local struct can own a heap buffer.
  Choosing stack storage does not by itself prohibit allocations inside its methods.
- Memory must be explicitly cleaned up. Reference counting may be offered as an
  opt-in mechanism; it must not be imposed on every object.
- Immutable strings, inspired by Go. Ownership of dynamically created strings,
  views/substrings, and their cleanup remains open.
- Analyzer-enforced attributes such as `@immutable` and `@data_class`; their exact
  guarantees remain open.
- Generics use `<T>`, leaving `[]` for arrays/indexing. Constraints and native code
  generation strategy remain open.
- Members are declared inside their class/struct, not as separate receiver methods.
- Allow partial classes through an explicit attribute such as `@partial`, and
  nested classes/structs. Scope and merging rules remain open.

### Ownership proposal (not accepted yet)

Use one owner per resource and temporary borrowed access. Keep the first rules
restricted enough to check functions against explicit signatures independently.
Attribute and builtin names below are illustrative, not settled syntax:

- `@owned`: responsibility for a resource. Resource-owning values cannot be copied
  by ordinary assignment; plain values without owned resources can be copied.
- `move(value)`: explicitly transfer ownership, invalidating the source until it
  is reinitialized. Moving a heap object's owner need not move the heap object.
- `@borrow` parameter: temporary read access. `@borrow_mut`: temporary exclusive
  write access. Borrowing does not transfer cleanup responsibility.
- Initially, parameter borrows cannot escape the call: no returning them, storing
  them in longer-lived fields/globals, or capturing them in escaping callbacks.
  Forwarding to another temporary borrow is allowed. Read borrows can coexist;
  a mutable borrow excludes other access to the same owned storage while active.
- `destroy(value)`: consume the owner and run its defined resource cleanup.
  Reject subsequent use, double destruction, and overwriting a live owner.
- Manual cleanup proposal: every normal scope exit must release or transfer its
  outstanding resources. All branches/loops must satisfy this; unsupported or
  unprovable cases are errors. Process termination/unwinding policy remains open.
- Optional alternative/addition: an explicit `@scoped` mode inserts cleanup on
  normal scope exits for any resource still owned. This would be deterministic
  generated code, without a GC or mandatory reference counting.

```plaintext
@owned
var first Buffer = Buffer.allocate(1024)

@owned
var second Buffer = move(first)

destroy(second)
// Using first or second here would be an error.
```

The initial restrictions deliberately defer persistent borrowed views, graph
back-references, partial moves, and self-referential objects. These matter for
WGodot; longer-lived access needs explicit lifetime/region rules or checked
handles/shared ownership before those patterns are supported. Thread sharing,
global access, callbacks, interfaces, generics, and foreign calls must preserve
the contracts too. This proposal is not a complete memory-safety specification.
Compiler speed must be measured; simple attribute syntax alone does not make
ownership checking cheap, and Rust build time is not a measure of borrowing cost.

## Declaration syntax

C-family braces and expressions, with Go-like `name type` declarations.
`@attribute` is preferred over `[attribute]`; final attribute grammar is open.
Prioritize simple, readable, searchable syntax. Express secondary modes through
compiler-recognized attributes; reserve new keywords for major language features.
Declarations are public by default. An attribute on a declaration group applies
to the whole group.

```plaintext
var something int32

@private
var (
    my_var1 int64
    my_var2 uint32
    abc string
)

class MyClass {
    static var some_field int8
    var another_field uint8

    @private
    var (
        field1, field2 string
        field3 int64
    )

    static var (
        something123 SomeOtherType
    )

    @private
    func some_func(param1, param2 string) Result<string> {
        // body omitted
    }
}
```

`Result<string>` illustrates generic syntax; it does not settle error handling.
The scope of `@private`, constructors, inheritance/interface syntax, statement
terminators, and the remaining expression/control-flow grammar are open.

## Imports and initialization

Import files, not Go-style directory packages. Imports are absolute, with aliases
and parenthesized multiline lists:

```plaintext
from root_proj.some_module import Something
from root_proj.another_module import (
    a_func as my_func, // aliasing works
    SomeOtherType,
)
```

- No relative imports or top-level script execution.
- Cyclic imports are allowed. Collect declarations before checking bodies so
  users do not need separate C/C++-style header files.
- Static fields initialize at process startup, not at first use.
- Requested ordering within import cycles: whichever is imported first from the
  main entry point initializes first. Exact traversal, transitive imports, order
  within a file, and reads of not-yet-initialized values remain open. Allowing
  declaration cycles does not itself resolve initialization dependencies.
- Exact mapping from dotted paths to `.atl` files, re-exports, and partial classes
  spanning files remain open.

## Project manifest and dependencies

An `atl.mod` file identifies the project root. Dependencies are Git hosted, with
versioned requirements and optional project-local module aliases:

```plaintext
module module_name

require github.com/username/some-lib v1.1.43 as some_lib
require something.org/x/some_lib v2.3.4 // indirect
```

- Record indirect dependencies too.
- Support repositories containing multiple projects; each required project has
  its own `atl.mod`.
- Dependency resolution, integrity/locking, default import names, and subproject
  version/tag rules remain open.

## Builds and conditional compilation

- Debug: source debugging with a PDB-like artifact that is fast to produce.
  Actual format, debugger compatibility, and incremental generation remain open.
- Release: strip all application/debug symbols; no reflection or RTTI metadata.
  The request to leave literally no symbols needs a precise boundary for native
  linking: required imports/exports and execution metadata are separate from
  removable debugging information.
- Initially support only `#ifdef` and `#endif`. No general macro expansion.
  Symbol definitions, nesting, and inactive-source handling remain open. Add more
  directives only for concrete project needs.

## Concurrency and embedded systems

- Prefer explicit OS threads in the C/C++/C# style over adopting Go's scheduler.
- Runtime performance and low memory use determine the final model. Thread pools
  and other scheduling options are not yet decided; goroutines are not ruled out.
- Consider Go-like `select` if its underlying communication model is useful.
  Channels and async/task features are not committed requirements.
- Embedded use requires control over runtime facilities and memory use, not just
  desktop thread choices. TinyGo is a reference for these constraints, rather than
  a reason to reject goroutines.

TinyGo's [original rationale](https://tinygo.org/docs/concepts/faq/why-a-new-compiler/)
covers MCU instruction sets, runtime size, RAM/flash placement, initialization,
and C interoperability. It is historical, not a current Go benchmark. Its
[build options](https://tinygo.org/docs/reference/usage/important-options/) and
[scheduler controls](https://tinygo.org/docs/guides/optimizing-binaries/) illustrate
explicit tradeoffs: no scheduler, allocation rejection, or allocation without
reclamation are different modes. TinyGo normally retains garbage collection;
Artoria's no-GC requirement stands.

Proposed architectural consequences, to decide when designing the runtime:

- Core code can run without an OS or scheduler; runtime facilities are optional.
- Allow explicit allocators and fixed-capacity storage. A possible `@noheap`
  function contract must cover callees too, including indirect calls; unknown
  allocation effects cannot silently pass as allocation-free.
- Support target memory layouts, ROM/flash constants, startup, interrupts, and
  native calling conventions without imposing desktop facilities on all targets.
- Keep fast builds viable without depending on expensive whole-program optimizer
  passes to remove unwanted runtime costs. Implement embedded backends later.

## Decisions before the first compiler

Discuss one group at a time, beginning with memory and value semantics:

1. Ownership, copying/moving, references, cleanup, and what memory mistakes the
   analyzer must reject. Include strings and resource-owning fields.
2. Essential grammar and types: initialization, literals, operators, conversions,
   nullability, arrays, functions, control flow, errors, and entry point.
3. Cross-file rules: name resolution, privacy, import cycles, startup order,
   inheritance/interfaces, partial types, and generic constraints.
4. First executable milestone: CPU/ABI, native library calls, object/executable
   output, linker, and debug information. Select a small language subset first.
5. Build workflow: dependency resolution, conditional symbols, incremental
   compilation, and which changes require rebuilding dependents.

Full concurrency and library design can follow the first useful native programs.

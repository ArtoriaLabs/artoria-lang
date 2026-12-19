# Code generation

Native targets and external emitters share the same [optimization pipeline](optimization.md).
Each function keeps typed operations and logical storage through optimization.
The compiler then selects portable instructions, leaving physical registers,
frame offsets and machine encodings to the backend.

Inside `src/compiler`, `frontend` owns syntax, types and analysis. `lower`
translates checked source to `ir`. `target` describes platforms and ABIs.
Machine encoders live in `backend/<arch>` and share object layout and
executable writers in `link`. `driver` owns commands, projects and builds.

## Native standalone programs

```text
atl build -target linux-arm64 -o controller tests/toolchain/fixtures/controller
atl obj -target linux-riscv64 -o board.o tests/toolchain/fixtures/standalone
atl link board.o - board
```

ATL emits machine instructions, resolves relocations and writes the target
image directly. A dash in the runtime position links an independent ATL object.

| System | Architectures | Objects and images |
| --- | --- | --- |
| Linux | AMD64, ARM64, RV64G, LoongArch64 (`loong64`) | ELF |
| Android | AMD64, ARM64 | Position-independent ELF executables for Bionic |
| Windows | AMD64, ARM64 | COFF, PE with unwind tables |
| macOS | AMD64, ARM64 | Mach-O with ad hoc signing on ARM64 |
| [Freestanding](firmware.md) | AMD64, ARM64, RV64G | Static ELF with an initial stack |

The ARM64 desktop tests compare direct and separate links, walk Windows
unwind tables and verify every signed macOS page. QEMU executes the
linked `no_std` fixture code with a Linux process entry and exit harness.
These checks leave native desktop OS integration untested.

Use `atl build -target android-arm64 -o tool main.atl` to build a command-line
program. The executable uses 16 KiB segment alignment. Set `TMPDIR` to a
writable directory if the process lacks access to `/data/local/tmp`.

## External tools

```text
atl ir -target lab-spark -o controller.air tests/toolchain/fixtures/controller
atl build -o spark.exe tests/toolchain/fixtures/backends/spark/backend.atl
atl emit -target lab-spark -backend ./spark.exe -o controller.rom tests/toolchain/fixtures/controller
```

`ir` saves the low-level program before register allocation. At `-O1`
and above it drops unreachable blocks and forwards adjacent temporary
stores into their reads. `-O0` preserves those intermediate steps.
`emit` passes the same program to an explicitly selected executable.
Only run trusted tools. They run with the caller's permissions. Neither
imports nor manifests run plugins.

The executable receives four arguments in order, the input path, a temporary
output path, the system and the architecture. Both paths are absolute.
Write the artifact to the given path and exit zero to publish it. A failing
process leaves the previous artifact intact. Custom names select source
conditions and identify the target to the tool. For example, `lab-spark`
defines `LAB` and `SPARK` in source files and manifests. A nonzero
`module.stack_size` provides the requested stack bytes and selects
`module.image_base` as the load address. The emitter places the stack
separately from the module's globals. The current data model
uses 64-bit pointers and little-endian words.

## Reading a program

```atl
import std.codegen

scoped data := input.read_text()?
scoped module := codegen.read(data)?
for fn in module.program.functions {
	for step in module.program.steps.slice(fn.first, fn.end)? {
		lower(step)?
	}
}
```

The versioned binary layout is defined in `std.codegen.format`. An unknown
version fails. Changes to enum ordering or instruction semantics require a
new version. Treat input as compiler output. An emitter must reject operations,
operand forms and external services it cannot implement.

* Run `startup` if nonzero, then `main`. These and call operands are symbol
  indices. Code symbols index the function table. Data symbols give section
  offsets. Each pointer relocation adds a symbol address to a stored word.
* A function owns a slice of slot widths. Local slot numbers begin at one.
  Reads, writes and references address a slot, a pointer stored in a slot,
  or a symbol, plus a byte offset. `read_signed` sign extends the loaded word.
  `call_buffer` takes a local address for a temporary argument or result.
  The callee cannot retain it. Emitters can treat it as `reference` or
  extend the slot's live range through the consuming call and reuse it
  after the last use.
* Lanes are short-lived values. Calls use `arg0` through `arg3` or the matching
  floating lanes, then indexed arguments. Return values use `result`, `fp0`,
  or `result` and `arg1` for a payload and status. Address returns may have a
  caller-provided first parameter.
* Labels name branch destinations. Conditional branches, selects and
  `set_if` consume the latest comparison, bit test or arithmetic condition.
  Moves and slot transfers preserve the condition. Comparisons use the
  operation's width in bytes. Signed and unsigned conditions are distinct.
  A `jump_table` consumes a one-based index in `result`. The first label is
  `value` and `target` is the number of consecutive labels.
* Packed arithmetic and shifts produce 16 bytes. The width specifies
  the element size. Integer addition, subtraction and multiplication wrap
  per element. `vector_mul` accepts 1-, 2- and 4-byte elements.
  `shift_vector` and `shift_vector_left` are logical right and left shifts
  by a positive immediate smaller than the element width in bits.
  Floating-point operations preserve scalar evaluation order per element.
  `splat` repeats the low element of an integer lane across a vector.
  `vector_sum` reduces the integer elements in `dst` modulo the element
  width. Only the low element of the result is defined.
* Atomic operations accept a naturally aligned 4- or 8-byte location in
  `src`. Load acquires and store releases. Swap, wrapping add and successful
  compare-exchange acquire and release. Compare-exchange takes the expected
  word in `dst` and replacement in `index`. It acquires on mismatch. All
  except store return the original word in `dst`.
* A hosted program can reference external runtime functions. Use `no_std`
  for independent targets. Large aggregate operations may need memory
  copy and zero implementations in the backend.

The reader checks symbol, function and slot ranges and builds each
function's control-flow graph. A tool that edits a module can call
`codegen.verify(module)?` again. Reuse a `codegen.FlowGraph` with
`graph.build(module.program, fn)?` to walk reachable blocks in
`graph.order`. Each block's `edges..limit` indexes `graph.edges`. A
conditional has the taken destination first, then fall-through.

For a custom target, `@extern("panel", "sample")` describes a host
service. An `import_call` indexes `module.program.bindings` with
`step.value`. Use `module.provider(binding)?`, `module.name(binding.symbol)?`
and `module.program.parameters.slice(binding.first, binding.limit)?`.
`binding.fixed` counts fixed parameters, `binding.output` gives the
result. The extension chooses the host calling convention.

The [Spark simulator and TypeScript emitter](../../tests/toolchain/fixtures/backends)
implement small integer subsets for the same controller program.

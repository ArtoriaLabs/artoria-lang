# Platform services and startup

A program imports standard modules on any target. The compiler includes
reachable ATL code from source. Portable algorithms can use fixed storage
or accept a writer directly. Use a provider for an application-wide choice.

## Compile-time providers

Any library can declare operations for the application to supply.

```atl
// std/platform/clock.atl
@provided @no_heap
func monotonic_ns() int64

@provided @no_heap
func unix_ns() int64

@provided
func sleep_ns(ns int64) Result
```

The entry project selects implementations in `atl.mod`. Hosted targets
supply defaults. Dependencies cannot silently replace them. A board can
provide just `monotonic_ns` for `Instant.now()`. Calendar arithmetic needs
no clock, even through `from std.time import leap`.

```text
module kernel
require ../drivers

#ifdef MY_OPTION1
image_base 0x80200000
stack_size 262144
#else
image_base 0x80300000
stack_size 262160
#endif

provide std.platform.heap from kernel.memory
provide std.platform.clock from drivers.timer
provide std.platform.console from drivers.serial
provide std.platform.sync from kernel.scheduler
```

`-D MY_OPTION1` selects the first layout. The entry manifest overrides
the selected service as a unit, including on a supported host. An omitted
operation stays unavailable. The compiler never mixes two implementations
of one service, such as allocating with one heap and freeing with another.

A provider defines or explicitly re-exports functions with the requested
names. Parameter types, borrowing, ownership, safety and declared effects
must agree. Calls are direct. A missing operation is a compile error when
reachable through a call, callback, dispatch, initializer or cleanup.
Use `#if provided(std.platform.clock.monotonic_ns)` for an explicit
alternative. A query checks the selected operation without calling it.

For example, `Path.stem()` needs no files. `Path.read_text()` uses
`std.platform.files.read_into` to fill a buffer. A read-only device can
supply that function alone. `Path.write_text()` then reports the missing
writer. Use `atl build -explain-dependencies main.atl` for a summary or
`atl explain main.atl std.platform.heap` to trace a particular service.

## Lifecycle

Declare at most one `@startup` and one `@shutdown` function per file.
Reachable use activates the defining file's hooks. Dependencies start
first and stop in reverse order. Cycles through either hook are compile
errors, even though ordinary imports may form cycles.

Hooks take no arguments and return nothing. A startup hook may return
`Result`. On failure the program shuts down previously started services
and exits with status 1. A Unix startup hook can instead receive the
process entry arguments `(argc int64, argv, env uint64)`.

Put `manual` in the entry manifest to call hooks explicitly, for example
to bring up memory and devices in separate boot phases. With automatic
startup, application code cannot call hooks directly.

## Target conditions

Use the same uppercase, prefixed target names in source and manifests,
including custom targets. Reserve `OS_` and `ARCH_` for target facts so
project flags cannot assert a second OS or architecture. Use `&&`,
`||`, `!` and grouping with `#platform` or source `#if`.

```atl
#platform OS_WINDOWS && ARCH_AMD64
```

An entry file excluded by `#platform` is skipped during checking. Importing
an excluded module is an error (E3226) at the import. Select the adapter
in the importing file or use a portable module such as `std.thread.platform`.

An OS named `amd64` on ARM64 selects `OS_AMD64 && ARCH_ARM64`. Keep CPU
features, execution constraints and available services separate. In
particular, ARM64 firmware with the MMU off needs alignment-safe loads,
stores and aggregate copies even when SIMD is available.

## Optional instructions

Use `#if ARCH_AMD64 || ARCH_ARM64` around imports and code that require
those backends. Within a target, `std.cpu` reports the features available
to the running program. Select a path outside the hot loop.

```atl
import std.cpu
from std.cpu import Feature, requires_cpu

@requires_cpu(Feature.aes, Feature.carryless_multiply)
@no_heap
func accelerated() { /* ... */ }

@no_heap
func process() {
	if cpu.has(Feature.aes | Feature.carryless_multiply) {
		accelerated()
	} else {
		portable()
	}
}
```

Every path to a direct call must establish all required features, either
by a guard with a constant mask or by the caller's own requirements.
The attribute adds no check at function entry. A guarded function cannot
escape as an ordinary callback. Put the guard in a wrapper to pass one.

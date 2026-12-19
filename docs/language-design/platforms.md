# Platform services and runtime selection

Proposal for replacing `no_std`. Keep explicit imports under one `std`
namespace. Select SDK sources, program startup and platform services
independently. A standalone process can still target a hosted OS.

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

Manifest conditions already accept command-line symbols such as
`-D MY_OPTION1`. Apply the same conditions to proposed `provide` lines.

- Bind only `@provided` declarations. Check signatures, borrowing, ownership,
  safety and effects. Emit direct calls. Keep related operations such as
  allocation, resizing and release with one compatible provider.
- Require exactly one implementation per reachable operation after generic
  specialization, including callbacks, dispatch, initialization and cleanup.
  Report missing services with a call path in application checks and builds.
  Keep ordinary import and type errors independent of provider availability.
- Reserve `#if provided(std.platform.clock.monotonic_ns)` for deliberate
  alternatives. Query the selected bindings before reachability analysis.
  An unsupported-operation stub is an explicit compatibility choice.

## Target conditions

Use the same uppercase, prefixed target names in source and manifests,
including custom targets. Reserve `OS_` and `ARCH_` for target facts so
project flags cannot assert a second OS or architecture. Support `&&`,
`||`, `!` and grouping in file constraints.

```atl
#platform OS_WINDOWS && ARCH_AMD64
```

An OS named `amd64` on ARM64 selects `OS_AMD64 && ARCH_ARM64`. Keep CPU
features, execution constraints and available services separate. In
particular, ARM64 firmware with the MMU off needs alignment-safe loads,
stores and aggregate copies even when SIMD is available.

## Library and runtime boundaries

Pass a writer to a streaming encoder so files, UARTs and device buffers
can coexist. Require seeking or filesystem semantics only where needed.
Use providers for application-wide defaults such as the heap.

Keep portable helpers such as string equality and list growth usable
without hosted startup. A growing map needs storage. An integer fixed map
can work without a heap. In-memory formatting should work without a console.

Packaging remains open. One candidate ships runtime sources and reuses
native fragments built for the same ABI, CPU features, alignment rules
and build policy. Bind provider calls at final link or rebuild affected
code when a provider was inlined. Record service requirements before
optimization so `atl check` can explain why a built-in operation such as
`List.reserve` needs a heap, even across separate compilation.

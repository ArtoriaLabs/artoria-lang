# Concurrency and embedded systems

## Native threads

```atl
job := Thread.start(checksum, bytes.view())?
@on_error defer job.join_discard()
other_work()?
value := job.join()?
```

- Each start creates an OS thread. A named worker takes one argument and
  returns `Result` or `Result<T>`. It can return plain data, an owned string,
  or an owned list of these values.
- Plain inputs are copied. Strings, slices, and lists of plain elements can
  be borrowed until join. A mutable borrow also excludes reads by the caller.
- `join()` consumes the handle and returns the worker's result. Use
  `join_discard()` to wait and release any payload. An error-path defer
  becomes inactive after a normal join. Join within a loop iteration.
- Worker checks follow callees, including interface methods. Reading files
  is supported. Mutable globals and direct console output are excluded.
- Import `std.os` for `os.parallelism()`. It estimates available CPUs and
  returns at least one.
  Thread pools and channels remain open.

## Protected storage

```atl
from std.sync.mutex import Mutex

func bump(counter Mutex<int64>) Result {
	scoped guard := counter.lock()?
	@borrow_mut n := guard.value()
	n = checked(n + 1)?
}
```

The guard keeps its mutex alive and releases the lock on destruction,
including on error exits. A view of the data cannot outlive its guard.
Release it before taking the same non-recursive lock again.

## Atomic words

`from std.sync.atomic import Atomic` provides `Atomic<uint32>` and
`Atomic<uint64>`. Keep each word in place and access it through its methods.
`load` acquires and `store` releases. `swap`, `fetch_add` and
`compare_exchange` return the previous word with acquire-release ordering on
updates. Compare the returned word with the expected value to detect success.
Addition wraps.

An `@thread_safe` foreign declaration promises its implementation is safe
to call from a worker. On an ATL function the author vouches for the raw
storage accesses. The compiler still checks the rest of its call graph.
On a `@no_copy` handle, `@thread_safe` allows concurrent readonly borrows
and places responsibility for its raw storage on the author. A generic
handle to an ordinary class requires an immutable or synchronized target.

## Embedded targets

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
- Allow explicit allocators and fixed-capacity storage. A possible `@no_heap`
  function contract must cover callees too, including indirect calls; unknown
  allocation effects cannot silently pass as allocation-free.
- Support target memory layouts, ROM/flash constants, startup, interrupts, and
  native calling conventions without imposing desktop facilities on all targets.
- Keep fast builds viable without depending on expensive whole-program optimizer
  passes to remove unwanted runtime costs. Implement embedded backends later.

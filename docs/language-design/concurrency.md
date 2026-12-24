# Concurrency and embedded systems

## Native threads

```atl
import std.thread

func both(data byte[]) Result<int64> {
	pending job := thread.start(checksum, data)?
	other_work()?
	return thread.join(move(job))
}
```

Each start creates an OS thread. The named worker takes one argument and
returns a self-contained Result. Plain inputs are copied. A string, plain
slice or thread-safe handle can be borrowed until join. An exclusive borrow
of a transferable owner also excludes reads. A borrowed worker must finish within
the starting function, even with `@depends`. It can hold a local descriptor.

Import `transferable` from `std.memory.ownership` and apply `@transferable`
to a struct, oneof or `@sealed` class to allow ownership to cross threads.
Stored types must also transfer. Both success and failure payloads are
checked. Concurrent access requires a separate guarantee. For raw storage
the author must ensure another thread may use and release it.

Use `SelfContained` from `std.generics` when a type must retain no outside
loans. Use `Transferable` when it must also be safe to move to another
thread. Plain values and owned strings satisfy both.

`thread.join(move(job))` consumes the owner and returns the worker's typed
result. Destruction waits and releases any result. A pending job therefore
finishes on an early error, before an earlier pending input is freed. If
the input is scoped, start and join in a helper taking a borrow, as above.
A scoped input would otherwise be destroyed before pending cleanup.

Checks follow callees, including interface methods. Workers may read files.
Mutable globals and direct console output are excluded. `std.os` provides
`parallelism()`, an estimate of at least one available CPU.

## Library schedulers

```atl
from std.generics import ResultType

@worker_start
func schedule<R ResultType>(entry, input, copy_size usize) Result<Task<R>> {
	return Task<R>.new(entry, input, copy_size)
}

// Callers see only the worker and its input.
pending task := schedule(checksum, data)?
```

The compiler checks the worker and infers its **whole** return type `R`.
The adapter must return an owning struct parameterized by `R`. Passing
addresses directly, providing explicit type arguments or taking the
adapter as a callback is invalid.

The scheduler owns the execution policy. If `copy_size` is positive, copy
that many bytes from `input` before returning. Otherwise preserve the word
as supplied, including a possible address. Call `raw.invoke_result` once
with separate aligned storage for `R`, then move the result out exactly
once with `raw.take<R>`. For a fresh native thread use `std.thread.context`
to prepare shared state before launch and enter the thread heap
on the worker. Failure or destruction must leave no work using the input.
A cooperative scheduler can cancel a task that has yet to start.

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

Freestanding code can use fixed-capacity storage and `@no_heap` without
a scheduler. Select `std.platform.heap` for dynamic allocation or
`std.platform.sync` for lock operations when needed.

# Concurrency and embedded systems

## Native threads

```atl
import std.thread

@thread_safe @pure
func count_zeroes(data byte[]) Result<usize> {
	var count usize
	for value in data {
		if value == 0 {
			count = checked(count + 1)?
		}
	}
	return count
}

func both(left, right byte[]) Result<usize> {
	pending job := thread.start_read(count_zeroes, left)?
	total := count_zeroes(right)?
	rest := thread.join(move(job))?
	return checked(total + rest)
}
```

Each start creates an OS thread. The callback takes one input and returns
a `Result`. Use a struct for multiple fields. ATL infers the types from the
callback and the input.

| Function | Callback | What the caller can do before join |
| --- | --- | --- |
| `start` | `Worker<I, R>` | Reuse the original plain value immediately |
| `start_read` | `Reader<I, R>` | Keep reading the shared input |
| `start_mut` | `Writer<I, R>` | Leave the input to the worker exclusively |

ATL [verifies the worker entry](../compiler/stack.md) separately and
passes its byte bound to the platform when starting the thread. The
platform adds room for native entry code and rounds the reservation.
A start can still fail. For example, Linux reports `OutOfMemory` for
a failed stack mapping with `ENOMEM` and `Busy` for a thread limit
reported as `EAGAIN`.

For platform code, `raw.callback_info(entry)` in an unsafe block returns
the native address and verified `stack_bytes`, including adapter code.
A zero-byte peak is valid for a frameless leaf. Native launch code still
needs its own stack allowance.

`thread.join(move(job))` returns the original result, including its error
type. Dropping a job waits and discards the result. A pending job therefore
finishes on an early error before an earlier pending input is freed. Scoped
cleanup runs first. Keep a scoped input in a caller or use a scoped job.

`Shareable` permits concurrent readonly borrows. `Transferable` permits
exclusive transfer between threads. A moved owner must be self-contained.
Import `transferable` from `std.memory.ownership` to declare this on a
struct, oneof or sealed class. Stored owners must also transfer safely.
`TransferableResult` checks both payloads. These bounds are in `std.generics`.

A function type marked `@thread_safe` requires its targets to pass the
transitive effect check. Workers may read files. Unsynchronized mutable
globals and direct console output are excluded. `std.os.parallelism()`
estimates the available CPU count.

## Ordered batches

```atl
from std.concurrent import gather_with
from std.net.http import Client, Response

func fetch(client Client, url string) Result<Response> => client.get(url)

func download(client Client, urls string[]) Result {
	scoped batch := gather_with(client, urls, fetch, workers: 8)?
	for batch.remaining > 0 {
		scoped response := batch.next()?
		println(response.status)
	}
}
```

Use `gather(items, work, workers: n)` for a one-argument callback. Both
functions wait for the batch. The positive limit includes the caller.
Helpers are native threads created for this batch. Each item runs once
on successful scheduling. A launch failure joins existing helpers before
releasing the inputs. Already started work can have side effects.

The outer `Result` reports scheduling failures. Consume each job's own
`Result` in input order with `next()`. Prove `remaining > 0` first.
Bind `outcome := batch.next()` to handle errors individually. Using `?`
propagates the first error encountered and cleanup drops unread items.
Use a direct loop when the work is tiny.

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

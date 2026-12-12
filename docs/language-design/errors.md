# Deferred calls, failures, and purity

- Support explicit Go-like `defer`. This is requested scheduling in source;
  it does not authorize automatic cleanup for unannotated resources.
- `defer call(...)` registers when reached, evaluates the callee/receiver/arguments
  then, and executes registered calls in reverse order when the function exits.
  Inner block exit does not execute them; registrations in loops accumulate until
  function exit, including error returns. Fatal aborts do not guarantee defers.
- Deferred destruction reserves a cleanup obligation while allowing ordinary valid
  use before exit. Reject moving, replacing, or destroying the scheduled resource
  in a way that would invalidate/double-run cleanup that can still execute. No
  implicit cancellation. Handling fallible deferred calls remains to be specified.
- `@on_error` on a `defer` selects only error returns from the containing function,
  including propagated/forwarded failures; success skips the call. Registration and
  argument evaluation still happen when reached. Ordinary and error-only defers
  share reverse registration order, filtering by exit outcome. Fatal aborts retain
  no cleanup guarantee. Available in ordinary functions as well as constructors.

```plaintext
// Constructor body; file and buffer are owned fields.
func new(@borrow path string) Result {
    this.file = File.open(path).return_err("opening file")

    @on_error
    defer this.file.destroy()

    this.buffer = Buffer.new(4096).return_err("allocating read buffer")
    return
}
```

Postfix `?` propagates a failure unchanged. Use `.return_err("context")` to attach a message.

```plaintext
func load_config(path string) Result<@owned Config> {
    file := File.open(path)
        .return_err("opening config")
    defer file.destroy()

    return Config.parse(file)
}
```

- In a `Result<T>` function, `return value` succeeds when returning a `T`.
  An expression already matching the declared return type is forwarded unchanged,
  including its error branch; otherwise wrap a matching success value once. Do not
  recursively flatten nested results. A fresh returned owner needs no temporary;
  eligible named owners transfer without a `move(...)` wrapper. Bare `return`
  succeeds in plain `Result` outside a `switch_err` handler.
- `return_err expression` explicitly returns failure from a compatible result
  function. A string literal creates a standard error referencing static text,
  without runtime allocation. Preconstructed errors must satisfy `IError` and the
  destination error/storage contract; no silent heap fallback for oversized values.
  Transfer a named owned error with `return_err err`. Run ordinary and
  error-only defers on this path. Returning an error as a successful payload of
  `Result<Error>` remains distinct. F-string diagnostics use the best-effort
  formatting contract and transfer their storage to the error.
- `.return_err("operation")` unwraps success or returns the error from the
  containing function, adding the supplied diagnostic context. This is a
  compiler-recognized control-flow operation on results, not an ordinary method
  that can secretly return from its caller. Requires a compatible result return
  type; plain `Result` supports it as a statement without a success value.
- `result := operation() ? return` returns from the containing function on success;
  on failure, assign the still-wrapped failed result for local handling. Evaluate
  the operation once and test its result tag, not payload truthiness. Forward the
  complete successful result with its ownership/dependencies, requiring a compatible
  return type and executing applicable defers. Success containing null/false/zero
  still returns. This is specifically the `? return` form; `??` stays null fallback.
- Evaluate the receiver once, preserve ownership/dependencies/qualifiers, and run
  registered defers on early return. Inside a callback it returns from that
  callback, not its outer caller. Unhandled results are compile errors.
- Keep `.on_error(handler)` for observing/logging a borrowed error. It preserves
  the result, so the error must still be handled or forwarded.
- Explicitly discarding an error is allowed. `.ignore_error()` consumes
  a plain `Result`, releasing any owned diagnostics; it does not undo side effects.
  A generic `Result<T>` must also account for any owned success payload before
  discard, rather than lose that resource.
- Returning `Config.parse(file)` evaluates parsing before deferred file cleanup.
  Returning a config that borrows from that file is rejected by lifetime checks.

Local result handling:

- `result.is_error()` inspects the tag without consuming anything.
  `result.is_err_of(target)` matches using the `errors.is` contract, including
  wrapped causes; it is false for success. Neither uses success-payload truthiness.
- Access `.error` only on a proven failure path and `.value` only on a proven
  success path. Reading does not transfer ownership. Extracting a payload with
  `move(...)`, or transferring it in a return position, consumes the owning result.
  `.ignore_error()` can consume a generic result on a proven failure path.
- `condition ? a : b` evaluates only the selected alternative. The specific form
  `return result.is_err_of(target) ? replacement : result` consumes the owned
  result: on a match, evaluate the replacement then release the original error;
  otherwise forward the original result. Replacement failure still releases the
  old error. Reject replacements retaining borrowed data from the discarded error.
  Matching by itself does not release diagnostics.
- `switch_err result` dispatches on errors; comma-separated case targets use the
  error-matching contract. `default` covers success and unmatched errors. Arms do
  not fall through and must resolve the original result. Returning a replacement
  from a matched error arm releases the original error; successful payloads are
  never silently discarded.
- Bare `return` inside `switch_err` forwards the current handler's complete result
  to a compatible enclosing function. This context does not extend into nested
  functions/callbacks. Explicit `return result` remains available. Ownership,
  dependency, and deferred-cleanup checks still apply to all handler paths.

```plaintext
func load_config_or_default(path string) Result<@owned Config> {
    result := Config.load(path) ? return

    switch_err result {
        case errors.NotFound, errors.EmptyFile:
            return Config.new()
        default:
            return
    }
}
```

Failures and remaining proposals:

- Recoverable failures, including invalid indexing and missing dictionary keys,
  must have an explicit error path instead of panicking. Use `Result<T>` where an
  operation can fail; no `@requires` system is needed for this design direction.
- Static checking enforces handling of declared failure paths, not discovery of
  every domain-specific bug or proof of every runtime input. True fatal failures
  remain fatal. Do not turn ordinary recoverable checks into aborts. If any normal
  runtime panic remains, recovery must be designed; no application-callable panic.
- Checked read indexing returns a result. Bounds/key checks happen at
  runtime when not statically known. A cheap proof can remove a redundant check
  without changing the expression's result type. Exact indexed-access borrowing
  and indexed writes still need specification.
- `.return_err()` without a message propagates the original error;
  with a message, retain the original cause and add the operation description.
- `@pure` guarantees that output depends only on explicit input values and the
  function has no externally observable side effects. Exclude mutable-global
  reads, clocks/randomness, I/O and caller-visible mutation. Local computation is
  allowed. This is stronger than shallow `@readonly`, independent of `@noheap`,
  and not needed for ownership checking. No implicit memoization is proposed.

## Result representation

- `Result` is a compiler-known generic value type with inline storage, not a heap
  class. Represent either a success payload or an error payload, sharing storage
  plus a discriminator where needed. Do not store two simultaneously live payloads.
  Ownership depends on the active payload; resource-owning results are not freely
  copyable. No allocation, reflection, or exception unwinding is inherent in wrapping.
- Compute layout from concrete types with deterministic rules. Reuse an invalid
  representation when valid for the whole type; otherwise use a tag and account
  for alignment. Calling convention may use registers or caller-provided storage;
  exact sizes/ABI and performance require target-specific implementation/measurement.
- `Result<T>` uses the standard error representation accepting `IError`; plain
  `Result` has no success payload. Support optional `Result<T, E>` for concrete
  error types implementing `IError`. Cross-error-type propagation needs a declared
  conversion; contextual messages require an error representation that supports them.

## Errors and diagnostics

Use a small interface implemented by error structs, without an exception-class
hierarchy or a mandatory universal error-code field. Diagnostic contract:

```plaintext
interface IError {
    @readonly
    func error() @borrow(this) string
}

struct ConnectionClosedError: IError {
    @readonly
    func error() @borrow(this) string {
        return "connection closed"
    }
}
```

- Support contextual wrapping that preserves the original cause. A wrapper owns
  its cause or carries a checked lifetime dependency; never retain a dangling local
  struct. Ownership follows propagation and is discharged by handling or explicit
  discard. No mandatory reference counting or garbage collection.
- Debug builds implicitly attach compiler-emitted file/line/column sites at error
  creation and explicit wrapping, rendered when reporting the error; no stack walk
  or mandatory long stack trace. Location encoding remains open. Release omits
  this debug-only metadata.
- Dynamic error construction APIs, exact matching/unwrapping signatures, and
  storage/ABI details remain open.

Storage and wrapping:

- Use an owning `Error` value as the default result's error carrier. Candidate
  release layout: an operations-table pointer plus one word of payload, which can
  hold a small inline value or a pointer to static/explicitly allocated storage.
  This is a starting layout, not a measured final ABI. Debug source information
  may require additional storage.
- Inline packing checks size/alignment at compile time; no silent heap fallback.
  A static error can reference immortal data. Larger runtime payloads use explicit
  allocation, or remain inline in a concrete `Result<T, E>`. The operations table
  selects message access, cleanup, and checked casts. Compute inline payload
  addresses when accessed; do not store pointers into a movable carrier itself.
- Out-of-memory errors must be reportable without allocation.
- A carrier owns dynamic payloads and their allocator association. Moving transfers
  responsibility; propagation/explicit discard eventually cleans the active error.
  Borrowed error views cannot outlive or permit relocation of their owner. No
  reference counting is needed for uniquely owned error/cause chains.
- A wrapping node owns the previous error plus its context.
  `err.wrap(message) Result` updates an owned error only after allocating the node;
  failure leaves the original error intact. The call exposes allocation and its
  failure, and can take an explicit allocator.
- `.return_err("context")` wraps only on the error path. If storing
  extra context fails, propagate the original error unchanged. This makes additional
  context explicitly best-effort under allocation failure; it never loses the
  original failure or recursively allocates to report out-of-memory. Direct
  `wrap` returns its failure when callers need to handle it.
- `error() @borrow(this) string` provides a borrowed message view, valid while the error
  is alive, or static text. A wrapper returns its local context; reporting traverses
  causes and writes the pieces. Exact message joining uses a separate fallible API;
  diagnostic formatting follows the f-string contract. Builder APIs remain open.

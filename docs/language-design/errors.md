# Deferred calls, failures, and purity

- `defer call(...)` evaluates the callee, receiver and arguments when reached.
  Run registered calls in reverse order on exit from the declaring block.
  Fallthrough, `break`, `continue`, `return` and propagated failure unwind
  only the blocks they leave, innermost first. Evaluate return expressions
  before cleanup. Fatal aborts do not guarantee cleanup.
- Each loop iteration releases its own registrations. Reuse fixed capture
  storage without heap allocation for registration. Apply ordinary inlining
  rules at the cleanup site. To retain resources across iterations, own them
  in a collection in the enclosing scope.
- Deferred destruction reserves a cleanup obligation while allowing ordinary valid
  use before exit. Reject moving, replacing, or destroying the scheduled resource
  in a way that would invalidate/double-run cleanup that can still execute. No
  implicit cancellation. Deferred calls must return nothing.
- `@on_error defer` shares the same registration order and runs only on an
  error exit. Leaving the block normally disarms it.
  A later failure outside that block cannot trigger it.

```atl
func new() {
    this.items = List<Template>.new()?
    @on_error defer this.items.destroy()

    this.slots = List<Slot>.new()?
}
```

## Typed results

```atl
oneof Result<T = void, E = CommonError> {
    Success(T)
    Err(E)
}

oneof CommonError {
    Overflow
    DivisionByZero
    Bounds
    OutOfMemory
    InvalidValue
    Inexact
    NotFound
    IO
    CapacityExceeded
    InvalidArgument
    AlreadyExists
    PermissionDenied
    Unsupported
    TimedOut
    Cancelled
    AssertionFailed
}
```

- `void` has one zero-sized value. Plain `Result` omits both arguments.
  `Result<T>` omits only the error type. `E` can be any suitable payload
  type, including a `oneof`, integer enum or raw code as in `Result<int64, uint8>`.
  No error interface is required.
- Import `CommonError` to name it. Generic defaults resolve at the declaration,
  so using `Result<T>` alone requires no such import. No global `errors` namespace.
- Reserve `CommonError` for primitive operations and failures shared across
  domains. `Overflow` covers both ends of an integer range. `CapacityExceeded`
  means a storage limit was reached, even if memory is available. Adding a
  variant requires updating exhaustive matches without a fallback.

## Propagation

```atl
oneof DatabaseError {
    RecordNotFound
    ConnectionUnavailable
}

oneof LoginError {
    UserNotFound
    InvalidPassword
    AccountLocked(until Timestamp)
    ServiceUnavailable
    Floodwait(try_in Duration)
    InternalError(cause CommonError)

    @from_err
    static func from_common(err CommonError) LoginError {
        return LoginError.InternalError(err)
    }

    @from_err
    static func from_database(err DatabaseError) LoginError {
        return switch err {
            .RecordNotFound => .UserNotFound,
            .ConnectionUnavailable => .ServiceUnavailable,
        }
    }
}

func check_rate(delay Duration) Result<void, LoginError> {
    if delay.ns > 0 {
        return_err LoginError.Floodwait(delay)
    }
    return
}
```

- `return value` wraps a matching success payload once. Forward an expression
  already matching the declared result unchanged. Preserve nested results.
  Bare `return` succeeds for `T = void`.
- `return_err expression` constructs `Err(E)`. The expression must fit `E`,
  even when `T` and `E` are the same type. Named owners can transfer in either
  return position. Both ordinary and error-only defers run on failure.
- Postfix `?` evaluates its operand once. Unwrap success or propagate failure
  from the current function or callback, running applicable defers. Matching
  error types forward unchanged, including existing causes and ownership.
- For propagation between different error types, the destination declares
  an infallible `@from_err` static method taking the source error and returning
  the destination error. `@from_err` implies `@no_heap`, including callees.
  Resolve one direct conversion statically and run it only on
  failure. Reject missing or ambiguous conversions. Do not search through
  intermediate types or apply conversions to ordinary assignments.
- Propagate exactly what `@from_err` returns. In the example, `UserNotFound`
  carries no database error. `InternalError(err)` explicitly stores its cause.
  The compiler never adds a hidden cause. Ordinary ownership rules apply.

## Handling results

```atl
func retry_delay(result Result<void, LoginError>) Result<Duration, LoginError> {
    switch result {
        case .Success:
            return Duration{ns: 0}
        case .Err(LoginError.Floodwait(delay)):
            return delay
        case .Err(err):
            return_err err
    }
}

result := delete_account(user_id)
if result is Result.Success {
    println("Account deleted")
}
// Rejected if the failure path leaves the result unhandled.
```

- Use ordinary `switch` and `is`. Only `Result` requires explicit failure
  handling on every path. Propagate, forward, handle an explicit `Err`
  pattern or deliberately discard the error. Testing success alone,
  observing the tag or logging via `.on_error(handler)` leaves that obligation.
- `.Err(_)` explicitly acknowledges any remaining failure. A general
  `default` or `_` cannot silently discard one. Inside an error match,
  ordinary exhaustiveness rules apply. Matching never releases an owner.
- `if result is Result.Err(err)` can handle the failure and return early.
  A direct guard such as `if save() is Result.Err(err)` must cover every
  failure and leave no payload requiring cleanup.
  Access `.value` only on proven success and `.error` only on proven failure.
  Reading borrows owned payloads. Moving one consumes the owning result.
- `.ignore_error()` explicitly discards a failure and releases its diagnostics.
  An owned success payload still requires cleanup or transfer.

## Recoverable failures and purity

- `assert(condition)` returns `Result` with `CommonError.AssertionFailed`
  on failure. `assert(count > 0, "empty batch")?` prints the optional literal
  on failure and propagates through normal cleanup. Assertions run in all builds.

- Recoverable failures, including invalid indexing and missing dictionary keys,
  require an explicit error path through `Result`.
- Static checking enforces handling of declared failures. A critical runtime
  failure may abort only when safe recovery is impossible. No application-callable
  panic.
- A proven-safe indexed read can omit the runtime check without changing
  the expression's result type.
- `@pure` guarantees that output depends only on explicit input values and the
  function has no externally observable side effects. Exclude mutable-global
  reads, clocks/randomness, I/O and caller-visible mutation. Local computation is
  allowed. This is stronger than shallow `@readonly`, independent of `@no_heap`,
  and not needed for ownership checking. No implicit memoization is proposed.

## Diagnostics

- Propagate `OutOfMemory` without allocating. Skip allocating context, dynamic
  formatting and boxing on this path. Runtime reporting must work with static
  text or bounded preallocated storage.
- `.return_err("operation")` propagates like `?` with added context.
  It requires an error representation supporting context.
  If adding the description fails, skip it and propagate the original error.
- Only the rich `Error` type supplies `has_cause(target)`. It searches the
  explicit diagnostic chain, excluding the exposed error. Context preserves
  the exposed identity. Match typed payloads directly, e.g.
  `if err is LoginError.InternalError(reason)`. Field names have no special meaning.
- Forwarding an error adds no cause nodes. Dynamic diagnostics own their
  storage and allocator association. Borrowed views cannot outlive the owner.
  Capture stack or propagation traces only in debug builds. Release builds
  retain explicit context and causes.

## Rich errors and storage

- `Error.Common(code)`, `Error.Native(code)` and `Error.literal("message")`
  need no allocation. `Error.box(value)?` explicitly requests fallible
  storage for a typed value.
  `err.wrap("operation")` returns a `Result` and updates the owner only on
  success. Failure leaves the original error intact. Reporting and
  destruction walk the chain iteratively.

- A one-byte `oneof` tag with at most 255 variants has room for success.
  If the success value fits in the error payload, they share that space.
  For example, `Result<uint32, QueueError>` with `Closed` and `Retry(uint32)`
  occupies 8 bytes in release builds.
- `Result<void, CommonError>` occupies one byte in release builds. A raw
  `Result<void, uint8>` has
  257 states and needs more than one byte.
- On AMD64, `Error` occupies a single word. Two low bits distinguish an
  aligned owner, a common code, a static literal descriptor and a native
  `int32`. The runtime owns the tag operations. Zero encodes success in
  `Result<void, Error>`.
- `Error.box(value, move(cause))?` attaches a cause explicitly. Inspect the
  public payload with `err.get<T>()`. Large `@no_copy` and owning payloads
  are borrowed from the diagnostic. Boxing a bare common code needs no heap.
- Debug results include a bounded trace of up to eight propagation sites.
  Use `result.print_trace()` after proving failure. Release results contain
  no trace storage.

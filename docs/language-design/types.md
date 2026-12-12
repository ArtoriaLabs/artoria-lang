# Types and memory

- Classes are heap allocated, with one parent class plus interfaces, like C#.
- Structs are inline values: locals use stack/register storage, fields live inside
  their containing object, array elements live inside array storage, and globals
  use static storage. Separate heap allocation is explicit; its spelling is open.
- Storage and ownership are separate: a stack-local struct can own a heap buffer.
  Choosing stack storage does not by itself prohibit allocations inside its methods.
- Memory must be explicitly cleaned up. Reference counting may be offered as an
  opt-in mechanism; it must not be imposed on every object.
- Cleanup timing is explicit in source: immediate calls or an explicit `defer`.
  No `@scoped` or unrequested destruction/unlocking/joining. The analyzer rejects
  missing required cleanup rather than inventing it.
- `.new()` and `.destroy()` authorize underlying allocation/deallocation without
  separate low-level calls. Support a replaceable default allocator and per-object
  overrides, including user-written allocators. See allocation rules below.
- Integer types have explicit widths, such as `int32` and `int64`; no `int` type.
- Immutable strings, inspired by Go; one `string` type with ownership/access modes
  for static text, dynamically owned storage, and borrowed views.
- Analyzer-enforced attributes such as `@immutable` and `@data_class`.
- `@readonly` applies to fields, variables, and instance methods. Type qualifiers
  such as `@immutable` apply at one level, not recursively to an object graph.
- Generics use `<T>`, leaving `[]` for arrays/indexing. Concrete type arguments specialize functions and records at build time.
- Members are declared inside their class/struct, not as separate receiver methods.
- Allow partial classes through an explicit attribute such as `@partial`, and
  nested classes/structs. Scope and merging rules remain open.

## Numeric literals and conversions

- Without an expected type, integer literals infer `int32` and decimal
  floating-point literals infer `float64`. A declaration, parameter, or return
  type supplies the expected type when available; no repeated cast is needed.
- Integer literals must fit their selected type. Reject out-of-range literals;
  do not automatically widen an oversized default `int32` to `int64`.
- Use `Type(value)` for explicit numeric conversion. A widening conversion such
  as `int64(uint8_value)` produces `int64` without an error path; the compiler
  recognizes that every source value is representable.
- Allow an ordinary conversion when the compiler proves it preserves the value,
  including proofs about the current value rather than only its full source-type
  range. Reject unproven conversions instead of silently losing information.
- `Type.try_from(value)` performs a checked conversion and returns `Result<Type>`.
  `Type.wrap(value)` explicitly selects integer wrapping to the destination width;
  e.g. converting a `uint32` value of 300 with `uint8.wrap(...)` yields 44.
- Ordinary integer arithmetic must be proved safe from overflow/underflow.
  Otherwise require a checked operation returning `Result` or an explicitly named
  wrapping operation. Wrapping must remain visible in source for code review.
- `float32` and `float64` use native IEEE arithmetic. Converting to a float can
  round. `int32.try_from(x)?` truncates a float toward zero before checking the
  integer range. NaN reports `errors.Invalid`, infinity or a value outside the
  destination reports `errors.Overflow`. The same rules apply to all integer widths.
- Use `Decimal("0.1")?` for exact base-10 quantities. Storage is a signed 128-bit
  integer scaled by 10¹⁸. Checked arithmetic reports `errors.Inexact` when the
  mathematical result needs more fractional digits.

```plaintext
count := 10                 // int32
ratio := 0.5                // float64
var total int64 = 10
var distance float32 = 0.5

var my_uint8 uint8 = 10
something := int64(my_uint8)
```

## Integer arithmetic

- Ordinary operators require a proof that the operation is valid. Use constants,
  type ranges, and straightforward local conditions with bounded analysis; no
  expensive whole-program search. Invalidate facts when mutation or writable
  aliases can change the relevant values. Acceptance is identical in debug and
  release and does not depend on optimization settings.
- `a.try_add(b)`, `a.try_sub(b)`, and `a.try_mul(b)` return `Result<T>` for operands
  of type `T`, reporting overflow/underflow. `a.wrap_add(b)`, `a.wrap_sub(b)`, and
  `a.wrap_mul(b)` explicitly select destination-width wrapping.
- `a.try_div(b)` reports division by zero and signed minimum divided by `-1`.
  Ordinary division requires proof that both failures are excluded.
- These are compiler-known primitive operations, not allocating method dispatch.
  Arithmetic failures can use static errors without allocation.

```plaintext
func increment(value uint8) Result<uint8> {
    if value == 255 {
        return_err "counter overflow"
    }
    return value + 1 // value is now known to be 0..254
}

func add_quantities(a, b int32) Result<int32> {
    return a.try_add(b)
}

func add_wide(a, b int32) int64 {
    return int64(a) + int64(b) // every possible sum fits int64
}

counter = counter.wrap_add(1) // uint8: 255 becomes 0
```

## Checked casts

Allow compiler-owned type identity/compatibility information for dynamic `is`/`as`.
This limited runtime type information remains in release builds where needed;
it does not expose reflection APIs.

- `value is T` checks compatibility; `value as T` returns a borrowed `T?` view,
  null on mismatch. Preserve readonly/mutable borrowing and source lifetime;
  do not allocate, retain, copy an owning value, or transfer ownership.
- Statically known upcasts require no runtime test. Dynamic checks use immutable
  records per participating type: an opaque identity, parent relationship, and
  supported interface entries. Dispatch references reach these records. No object
  registry, per-object registration, field enumeration, or type-name lookup.
- Exact-type tests can compare identities; ancestor/interface tests may traverse
  the corresponding records. Do not promise constant-time arbitrary casts or zero
  metadata cost. Record layout and cross-module identity/ABI remain open.
- `errors.as<T>(err)` searches the error and its cause chain, returning a readonly
  borrow tied to the root error. Ordinary `err as T` checks only that value.
- Go-style `errors.is(err, target)` is semantic/identity matching, not just a type
  test. Use explicit matching contracts instead of reflective struct comparison;
  identical message text alone does not make errors equivalent.
- Optional `IWrappedError` exposes a borrowed cause; optional error
  matching exposes a `matches(target)` operation. Compiler-checked interface casts
  discover these capabilities without a general reflection system. Start with
  single-cause wrapping; multiple-cause aggregation is not required yet.

# Collections and text

## Arrays, slices, and lists

- `T[N]` is a fixed-length array with inline element slots, following struct storage
  placement. Its length cannot change.
- `T[]` is a borrowed view of existing contiguous elements, represented by a storage
  reference and length. Creating a view does not allocate/copy elements, transfer
  their ownership, or authorize resizing. Access follows the applicable qualifiers.
- Read suffixes left to right. `T?[]` holds nullable elements, `T[]?` is a nullable
  view and `T?[]?` permits both. An empty view can still be present.
- `List<T>` is a small inline owner of separately allocated growable element
  storage. Methods can grow that storage; operations requiring allocation expose
  failure through `Result`. Use `.append_reserved(x)` in `@noheap` code. It reports
  `errors.Bounds` when `.len == .capacity`. Normal `.append(x)` grows as needed.
- `.view()` borrows the entire contents and cannot fail. `.slice(...)` borrows a
  checked subrange and returns a result; bounds failures require handling. Both
  retain the backing-storage dependency without copying elements.
- `items[i]? = value` checks the index once before evaluating the right side.
  Omit `?` on writes when the compiler proves the index in range. Use
  `(items[i]?).x = value` to update a field. An indexed read normally copies
  a plain value. `@borrow_mut item := items[i]?` and borrowed parameters
  work directly on the element and keep its storage valid through last use.
- Reject destroying or relocating backing storage while a view can still be used.
  This includes moving an inline array and list operations such as `reserve` that
  can relocate storage. The restriction ends after the view's final use.
- Element ownership remains explicit: `List<@owned T>` destroys its owned elements
  before releasing collection storage; `List<@borrow(source) T>` releases its
  collection storage without destroying the borrowed targets. `destroy()` on the
  list authorizes this cleanup according to its element contract.
- `.insert(i, x)` accepts indices through `.len`. Both insertion and replacement
  (`.set(i, x)`) consume owned inputs even on failure. `.remove(i)` shifts later
  elements left. `.swap_remove(i)` fills the gap with the last element in constant
  time. Both return the removed element, including its ownership.

Iteration:

- `for element in collection` iterates fixed arrays, slices, and lists;
  `for index, element in collection` also supplies the index. Evaluate the
  collection expression once. Support ordinary `break` and `continue`.
- `for a, b in zip(left, right)` walks two collections up to the shorter length.
  Both inputs are evaluated once. `@borrow_mut` requires disjoint writable inputs.
- Elements are readonly borrows by default, following shallow access rules.
  Iteration does not copy whole structs, move owners, or retain shared references.
- `for @borrow_mut element in collection` grants exclusive mutable access to
  each actual element when permitted by the source/element qualifiers. Reject
  conflicting access and retaining a mutable element borrow into a later iteration;
  this mode cannot override immutable or readonly targets.
- Keep backing storage valid throughout traversal. Reject resizing, removal, or
  destruction during iteration; retained views also follow normal lifetime checks.
- Built-in iteration uses its normal termination check to yield valid elements,
  without a per-element `Result` or a heap-allocated iterator object. Arbitrary
  indexing retains its checked-access contract.

```plaintext
func reset_positions(@borrow_mut positions Position[]) {
    for @borrow_mut position in positions {
        position.x = 0
        position.y = 0
    }
}
```

## Maps

Import `Map` from `std.collections.map`. Keys can be integers, enums, booleans
or strings. Values can be plain values or strings. `Map<string, int64>.new()?`
creates an empty owner. Use `defer counts.destroy()` as for lists.

- `counts[key]? = value` inserts or replaces. The map copies string inputs.
- `count := counts.entry(word, 0)?` borrows the stored value, inserting the
  initial value only on a miss. Plain values are writable in place. Strings
  stay readonly. Finish using the borrow before mutating the map again.
- `counts[key]` returns a result with `errors.NotFound` for missing keys.
  A returned string borrows the map. `counts.find(key)?` gives a nullable index.
- `for key, value in counts` walks pairs. A single binding iterates values.
  `@iter(keys, values)` names readonly methods returning slices borrowed from
  the receiver. `@iter(values)` uses integer indices for a two-binding loop.
- `keys()` and `values()` borrow dense views in matching order. `remove(key)?`
  reports whether a key existed and can move the last pair into the gap.
- Other structs and classes can opt into brackets with `@operator(index)`
  on a readonly `get(key)` and `@operator(set)` on `set(key, value)`.
  Both return results. An `@operator(len) @pure func len() int64` method
  also supplies `x.len`, `len(x)` and the nonempty test `if x`.

## Strings

- Use one `string` type rather than separate owning-string and string-view types.
  Literals reference static storage and require no cleanup. Dynamically owned
  strings use `@owned`, explicit destruction, and normal move rules.
- Borrowed strings reference existing storage; the analyzer ties their validity
  to its owner. Substrings are borrowed views without copying. Reject returning
  a view into storage destroyed on function exit.
- `.clone()` explicitly copies text into independent owned storage and returns
  `Result<@owned string>`. No implicit cloning, allocation, or reference counting when
  assigning/passing a view.
- `text.index_of(needle)` returns an optional byte offset. `contains` tests
  presence. An empty needle matches at zero.
- Use `for line in text.lines()` for LF or CRLF lines, `.fields()` for runs
  between ASCII whitespace, and `.split(sep)` to retain empty fields.
  `.split("")` yields UTF-8 scalars, passing through invalid bytes individually.
  These loops borrow slices and accept an optional leading ordinal binding.

Interpolation syntax:

- Opt in with `f"text {expression}"`; ordinary string literals do not interpolate.
  Use typed formatting without reflection. Do not use `%` as string-formatting
  syntax. Support f-strings directly in `return_err`, as in the example below.
- F-strings produce an owning string directly, with no `Result` or per-use
  `.return_err()`. Named results follow normal explicit cleanup/transfer rules.
- Formatting is for diagnostics/display and general textual representation, with
  no round-trip parsing guarantee. Exact conversions/serialization use separate
  APIs with explicit error handling where needed.
- Use an `IRepr` contract: `@readonly func repr(@borrow_mut out ReprWriter)`.
  Return nothing; handle any fallible operations internally and write diagnostic
  markers for unavailable representations. Use direct calls or ordinary interface
  dispatch. Unsupported formatting must be diagnosed through type checking.
- Representation methods write directly into the destination, avoiding separately
  allocated strings for each interpolated value. Integer formatting can use bounded
  stack scratch space. Inputs are borrowed during formatting; internal scratch and
  output construction buffers are managed by the formatting operation.
- Formatting is best effort. On output allocation failure, release partial storage
  and return a static marker such as `<formatting unavailable: out of memory>`;
  reporting this failure must not allocate. An owning string can use static fallback
  storage, for which destruction performs no deallocation.
- `return_err f"..."` transfers the diagnostic storage to the returned error.
  Failure to allocate required diagnostic/carrier storage uses an allocation-free
  static fallback, rather than requiring another allocation to report failure.
- Unnamed f-string arguments borrowed by a call are automatically destroyed at
  the end of the complete containing expression, including normal early-error
  exits. Nested calls can use derived borrows until that expression completes;
  reject borrowed results escaping the temporary's lifetime.
- Passing a fresh f-string to an owning parameter transfers responsibility to the
  recipient; do not also destroy it at the caller's expression boundary. Named
  owners still require explicit cleanup or transfer, e.g. `move(message)`. This
  convenience does not introduce automatic cleanup for ordinary named resources.
- Escaping, format options, and exact writer APIs/layout remain open.

```plaintext
debug_log(first_line(f"Player: {name}\nScore: {score}"))
// Both calls borrow. Destroy the formatted string after debug_log returns.

label.set_text(f"Score: {score}")
// An owning set_text parameter transfers the string into the label.
```

```plaintext
func validate_quantity(quantity int32) Result<int32> {
    if quantity <= 0 {
        return_err f"quantity must be positive, got {quantity}"
    }

    return quantity
}
```

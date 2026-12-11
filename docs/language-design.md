# Artoria language design

Working design: requirements below are agreed direction; items marked open or
proposed still need a decision. Examples describe syntax, not complete programs.

## Purpose

- A personal, strongly typed native language combining useful parts of Go and C#.
- Add features for actual project needs. Avoid legacy features and speculative
  generality; improve heavily used features instead.
- Fast development builds and fast generated programs are both priorities.
- Write less while retaining explicit control. Infer obvious information, such as
  a local's type, and avoid temporary variables or wrappers with no useful purpose.
- Explicitness should expose meaningful choices, not repetitive syntax. Frequently
  used features such as string interpolation must stay concise and readable.
- First target: Windows. Later: Linux, using the available VM, then Android.
  Embedded systems are also a future target; no board/CPU is selected yet.
- Source extension: `.atl`. Compiler command: `atl`.

Intended projects:

| Project | Local source | Motivation |
| --- | --- | --- |
| WGodot | `E:\woto\programming\cpp\wgodot` | Own Godot fork; C++ build times impede iteration, including after gd2cpp improved GDScript execution. |
| freqtrade | `D:\aliwoto\programming\py\crypto\freqtrade` | Rewrite a growing Python codebase; work on `master_strategy.py` stalled despite using NumPy/pandas. |
| Other backends | Various | Use Artoria for everyday project development. |

## Compiler and runtime

- Bootstrap compiler, including lexer/parser/analyzer, written in Go. Eventually
  rewrite the compiler in Artoria.
- Own native code generator; no LLVM backend. Linker strategy and first CPU
  architecture remain open.
- Explicit source hints for optimization decisions such as inlining and likely
  branches. Avoid expensive optimization discovery. Exact syntax, hint guarantees,
  and the boundary between routine code generation and opt-in optimization are open.
- Humans and AI agents choose among supported storage/optimization/ownership modes.
  The compiler/analyzer enforces the selected rules across the codebase; annotations
  are not permission to trust unchecked claims. Keep semantic requirements distinct
  from performance hints, whose benefit depends on the workload.
- Go-inspired runtime/library facilities, adapted to native manual memory
  management. No managed execution environment or garbage collector in Artoria
  programs. The bootstrap compiler being written in Go is a separate concern.
- No reflection, runtime field inspection, or type lookup by name. Allow compact
  compiler-generated type identity/compatibility information for checked casts.
  Adapt useful Go library designs using generics and explicit contracts.
- No ClassDB/ObjectDB-style foundation, universal object registry, or automatic
  object IDs. Ordinary objects use native storage and direct typed access.
  Specialized tracking containers require explicit selection for a concrete need.
- Low-level `unsafe` facilities can be introduced when needed.

## Types and memory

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
- Generics use `<T>`, leaving `[]` for arrays/indexing. Constraints and native code
  generation strategy remain open.
- Members are declared inside their class/struct, not as separate receiver methods.
- Allow partial classes through an explicit attribute such as `@partial`, and
  nested classes/structs. Scope and merging rules remain open.

### Numeric literals and conversions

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
- Mixed typed arithmetic and detailed floating-point precision/range policies
  remain to be specified.

```plaintext
count := 10                 // int32
ratio := 0.5                // float64
var total int64 = 10
var distance float32 = 0.5

var my_uint8 uint8 = 10
something := int64(my_uint8)
```

### Integer arithmetic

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

### Checked casts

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

### Ownership

Use one owner per resource, borrowed access tied to an owner/access token, and
explicit mechanisms for persistent references. Check functions against contracts.
The ownership direction is accepted; detailed checking rules remain to be completed:

- `@owned`: responsibility for a resource. Resource-owning values cannot be copied
  by ordinary assignment; plain values without owned resources can be copied.
- Parameters of classes, strings, containers, and resource-owning structs default
  to readonly borrowing. Scalars and plain self-contained resource-free structs
  use value copies. Explicit `@borrow` can avoid copying a large plain value;
  `@borrow_mut` requests exclusive mutable access and `@owned` receives ownership.
  Defaults follow type categories, not size-based optimization guesses.
- Local `:=` preserves modes and dependencies already declared by its initializer;
  repeating the attribute is optional. Explicit annotations can document/check the
  mode but cannot silently change ownership. Resource-free copies/static literals
  need no `@owned`. Establishing a new borrowed alias from an owner still requires
  an explicit mode, such as `@borrow view := text`.
- `move(value)`: explicitly transfer ownership, invalidating the source until it
  is reinitialized. Moving a heap object's owner need not move the heap object.
  Return positions transfer eligible owned locals/parameters and owned result
  payloads according to the return contract without requiring `move(...)`.
  This never acquires ownership from a borrow or cancels pending deferred cleanup.
  Local transfers such as `config := move(result.value)` remain explicit.
- `@borrow` parameter: temporary readonly access at the borrowed level.
  `@borrow_mut`: temporary exclusive write access at that level. Neither
  recursively qualifies descendants or transfers cleanup responsibility.
- Ordinary parameter borrows cannot escape their call. Longer-lived borrows need
  an explicit contract connecting their validity to a live owner or access token.
  Forwarding temporary borrows is allowed. Read borrows can coexist; a mutable
  borrow excludes competing access to the protected storage at its level.
- `value.destroy()`: consume the owner and run its defined resource cleanup.
  Reject subsequent use, double destruction, and overwriting a live owner.
- Every normal scope exit must release or transfer its outstanding resources,
  including explicitly deferred cleanup. All branches/loops must satisfy this;
  unsupported or unprovable cases are errors. Error returns are normal exits too.

```plaintext
func use_buffer() Result {
    first := Buffer.new(1024).return_err()

    second := move(first)

    second.destroy()
    // Using first or second here would be an error.
    return
}
```

An owner cannot be moved twice, even in sequential calls. A global owning variable
therefore cannot be consumed by arbitrary functions as if each invocation received
a fresh resource. Taking ownership from shared storage needs a synchronized slot
with an explicit empty state; a later take must report empty.

Function contracts must preserve ownership, access, and thread requirements through
globals, callbacks, interfaces, generics, and foreign calls. This is not a complete
memory-safety specification. Compiler speed must be measured; attribute syntax
alone does not make checking cheap.

### Return ownership and dependencies

- Annotate return types with ownership/access modes: `@owned T`, `@borrow T`,
  or inside a result, e.g. `Result<@owned string>` for an owned success payload.
- `@borrow(source) T` attaches the source dependency to that specific returned
  type, including inside nested generic arguments. Source names refer to signature
  parameters or `this`. Carry the dependency through enclosing types and verify
  the implementation against it; no runtime registry or recursive immutability is
  implied. No duplicate function-level dependency annotation is required.
- Function-level `@depends(...)` describes a whole-result dependency; it does not
  select an individual nested borrow. Retain it for aggregate dependencies,
  including constructors storing borrowed fields. Ownership of an outer value
  does not erase the dependencies of its contents.
- A borrowed return without a declared dependency must reference program-lifetime
  storage, such as a literal. It cannot borrow a local or parameter silently.
- Callers use the signature to check lifetimes. No implicit clone or retain makes
  a borrowed return independent; `.clone()` explicitly creates owned string storage.

```plaintext
func read_text(path string) Result<@owned string>

func first_line(text string) @borrow(text) string

func application_name() @borrow string {
    return "Artoria"
}
```

For an eager split API, `Result<@owned List<@borrow(this) string>>` expresses
owned entry storage containing views into the receiver's text.

### Arrays, slices, and lists

- `[N]T` is a fixed-length array with inline element slots, following struct storage
  placement. The array itself requires no separate allocation; owning elements can
  still have their own resource obligations. Its length cannot change.
- `[]T` is a borrowed view of existing contiguous elements, represented by a storage
  reference and length. Creating a view does not allocate/copy elements, transfer
  their ownership, or authorize resizing. Access follows the applicable qualifiers.
- `List<T>` is a small inline owner of separately allocated growable element
  storage. Methods can grow that storage; operations requiring allocation expose
  failure through `Result`. Exact layout, capacity policy, and APIs remain open.
- `.view()` borrows the entire contents and cannot fail. `.slice(...)` borrows a
  checked subrange and returns a result; bounds failures require handling. Both
  retain the backing-storage dependency without copying elements.
- Reject destroying or relocating backing storage while a view can still be used.
  This includes moving an inline array and list operations such as `reserve` that
  can relocate storage. The restriction ends after the view's final use.
- Element ownership remains explicit: `List<@owned T>` destroys its owned elements
  before releasing collection storage; `List<@borrow(source) T>` releases its
  collection storage without destroying the borrowed targets. `destroy()` on the
  list authorizes this cleanup according to its element contract.
- Initialization, index types, slice-range conventions, and indexed writes remain
  to be specified.

Iteration:

- `for element in collection` iterates fixed arrays, slices, and lists;
  `for index, element in collection` also supplies the index. Evaluate the
  collection expression once. Support ordinary `break` and `continue`.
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
func reset_positions(@borrow_mut positions []Position) {
    for @borrow_mut position in positions {
        position.x = 0
        position.y = 0
    }
}
```

### Strings

- Use one `string` type rather than separate owning-string and string-view types.
  Literals reference static storage and require no cleanup. Dynamically owned
  strings use `@owned`, explicit destruction, and normal move rules.
- Borrowed strings reference existing storage; the analyzer ties their validity
  to its owner. Substrings are borrowed views without copying. Reject returning
  a view into storage destroyed on function exit.
- `.clone()` explicitly copies text into independent owned storage and returns
  `Result<@owned string>`. No implicit cloning, allocation, or reference counting when
  assigning/passing a view.
- String layout and builder APIs remain open.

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

### Readonly access, immutable data, and results

Accepted syntax direction:

```plaintext
func something() Result<@owned @immutable SomeType> {
    // body omitted
}
```

- Qualify types, including generic arguments, with `@immutable`; do not add a
  separate declaration-level form or `@immutable_return`. Scalars such as `int32`
  need no such qualification.
- Support `Result<T>` and plain `Result` for success/error without a success value.
  Success returns need no `Result.ok(...)` wrapper. Error representation,
  construction, and propagation are described below.

Shallow qualification is a requirement:

- `@borrow` provides a temporary readonly view; it does not permanently make the
  underlying object immutable. `@borrow_mut` grants exclusive access at that level.
  Descendant access follows the descendant's own qualifiers and access contracts.
- `@borrow catalog Catalog` and `@borrow catalog @immutable Catalog` provide the
  same shallow readonly borrowed view; prefer the shorter form. Either accepts a
  mutable or immutable source without granting mutation rights. Preserve the
  readonly access through aliases and calls; borrowing never removes a source's
  qualifiers. Once the borrow ends, the owner's own type determines its access.
- `@readonly` fields/variables cannot be reassigned after permitted initialization.
  A readonly reference binding alone does not make the referenced object immutable.
  Inline struct fields are part of that binding's value; referenced objects remain
  governed by their own access qualifiers. Initialization rules remain open.
- `@readonly` methods protect the receiver at its qualified level. This is not
  recursive graph immutability or purity; descendant/global effects follow their
  own contracts. Qualifiers cannot be discarded through aliasing or helper calls.
- `@immutable T` prevents mutation at that type level. It does not automatically
  qualify the types of its fields, container elements, or descendants. Qualify
  those separately where needed. Conversion/construction and inline aggregate
  access details remain open; do not silently substitute deep immutability.
- Lifetime checks remain necessary through derived references: borrowing a child
  owned by a parent can prevent destroying that parent, even with shallow access
  qualifiers. Storage overlap and descendant races must still be checked.
- `Shared<@immutable Catalog>` does not by itself make mutable descendants safe to
  share across threads. Their own synchronization/access contracts still apply.
- Result's success/error tag and payload slot are fixed after construction. The
  payload type controls its own mutability: `Result<T>` does not automatically
  make a referenced `T` deeply immutable. Consuming a result can transfer ownership
  without mutating the payload. Immutability does not itself extend a lifetime.

```plaintext
// Inside a result-returning function; cleanup omitted to show access rules.
@owned
var catalog @immutable Catalog = Catalog.new().return_err()
catalog.something = other_value          // error at the catalog level
catalog.something.deeper_level = 120     // governed by the deeper field/type
```

### Persistent references

Accepted modes; implementation/API details still need specification:

| Mode | Behavior |
| --- | --- |
| Direct checked borrow | Native reference whose owner must outlive its declared dependents; no counter or object registry. |
| `Tracked<T>` + `Weak<T>` | Explicitly tracked owner; weak references do not keep the target alive. Owner destruction invalidates later acquisitions. |
| `WriteAccess<T>` | Explicit protected access acquired from a weak reference. `exists()` reports success; `value()` is usable only for successful access; `release()` consumes the token. |
| `Shared<T>` | Explicit `retain()` creates another owner; explicit `release()` consumes one; last release destroys the target. |

- `Tracked<T>.adopt(...)` and `Shared<T>.adopt(...)` consume an existing owner.
  These describe ownership conversion, not an alternative constructor name.
- Tracked destruction prevents new acquisitions and coordinates with active access
  before freeing the target. A known outstanding access in the same execution
  context must not allow a self-deadlock. Failed access tokens are released too.
- Only selected allocations carry control metadata. Weak metadata remains alive
  until weak references are released; no global registration or ID lookup.
- Acquiring access combines liveness checking with protection for the entire use
  interval. A successful check followed by unprotected pointer use is insufficient.
- Shared/weak reference accounting does not synchronize mutable object contents.
  Concurrent accounting requires appropriate atomics; single-thread restrictions
  must be checked if a cheaper mode is provided. Strong cycles need non-owning links.
- `Shared<@immutable Catalog>` accounts for the catalog/snapshot ownership, not
  automatically each entry. Ordinary assignments never silently retain references.

### Declared lifetime dependencies

- Start with direct references whose validity is tied to an explicit owner. A
  returned/stored reference must carry that dependency in its contract. Destruction
  and relocation are rejected while dependent references can still be used. This
  needs no universal lookup table or reference counter.
- `@depends(catalog)` on a constructor declares that the created object
  may retain the parameter borrow for its lifetime. A field marked `@borrow`
  stores the non-owning reference. The constructor body must satisfy that contract;
  a normal temporary parameter borrow cannot be retained without it.
- Reading a count and storing the scalar requires no retained dependency. Stored
  references do. Dependencies follow moves, owning containers, and returned values;
  factory signatures must preserve them rather than erase them. Initially readonly
  borrowed fields avoid needing a separate dependency-rebinding rule.

```plaintext
class Strategy {
    @readonly
    @borrow
    var catalog Catalog

    @depends(catalog)
    func new(@borrow catalog Catalog) {
        this.catalog = catalog
    }

    func destroy() {
        // catalog is borrowed; this object does not destroy it.
    }
}
```

Further candidate for shared-lifetime graphs:

- For graphs with a shared lifetime, offer explicit lifetime groups/arenas. Stable
  direct links can form cycles; the group owns storage and is explicitly destroyed
  after external dependencies end. Live objects cannot be individually destroyed
  or their storage reused while links to them may remain. Logical removal is a
  separate operation, so this choice may retain memory until group destruction.
- Persistent graph links and permission to read/write through them must be separate:
  otherwise a permanent borrow would prevent future mutation. Explore checked
  access permissions for a group, with shared reads or exclusive writes. Restrict
  simultaneous mutable aliases unless disjointness is established. A group lifetime
  alone does not prevent races or conflicting aliases.
- Catalogs can share one stable owner/group lifetime without per-entry counts,
  with worker completion required before explicit destruction. Hot-loop references
  can use direct access while their lifetime and access permissions remain valid.

Detailed rules for multiple dependencies and graph access permissions still need
specification. These belong in the initial design, even if implementation is staged.

### Allocation and destruction

Accepted direction:

- `Type.new(...)` always returns `Result<@owned Type>`, including construction whose body
  has no fallible work. Allocation/initialization failure publishes no object.
- Construction obtains storage through the selected allocator; final destruction
  returns it through the matching deallocator after resource cleanup. Base
  construction/cleanup uses the existing allocation and never allocates/frees it
  again. Parent calls remain explicit and optional, subject to resource checks.
- Treat allocation/deallocation as a matching pair, including allocator instance
  and allocation layout. Moving, returning, or sharing an owner must preserve this
  association. Selecting another default must not change how existing objects free.
- Stateful allocators must outlive outstanding allocations and any tracking/control
  records allocated from them. A pool cannot reset/free storage still in use.
- Per-object selection concerns that allocation, not all allocations in the
  constructor or descendant objects. Pass an allocator explicitly when a container
  or factory should use it internally.

Per-object selection:

```plaintext
func run_scene() Result {
    @owned
    pool := PoolAllocator.new().return_err("creating scene pool")
    defer pool.destroy()

    @owned
    @allocator(pool)
    player := Player.new().return_err("creating player")
    defer player.destroy()

    // Use player. Defers destroy player before pool.
    return
}
```

- `@allocator(pool)` selects the allocator for the direct `Type.new(...)`
  initializer; it cannot retroactively change an arbitrary factory's allocations.
  The dependency on a stateful allocator follows the resulting owner.
- Prefer statically known allocator calls where possible. If allocator choice
  escapes through a common type, preserve enough runtime information to free
  correctly. Representation/ABI is open; no global registry is required.
- A fallible constructor body declares `Result`; the external `Type.new(...)`
  call still returns `Result<@owned Type>`. Success must initialize all required fields
  and transfer their resource obligations to the completed object.
- On constructor failure, explicitly registered cleanup releases acquired resources
  before `.new()` frees the enclosing raw allocation through its matching allocator.
  Use `@on_error defer` or explicit cleanup branches. Reject error exits that leave
  acquired resources outstanding. Never automatically call the whole object's
  `destroy()` on a partially initialized instance.
- Exact allocator interface, default-selection syntax, allocator implementation
  trust boundary, and detailed initialization/base-construction checks remain open.

Destruction error policy:

- `func destroy()` has no result and consumes the owner. A conforming allocator
  must accept deallocation of its valid live allocations without a recoverable
  failure. Unexpected failure to uphold that contract is a fatal runtime/allocator
  fault; it does not restore a usable, possibly partially destroyed object.
- Fallible work such as saving, flushing, or committing has a separate `Result`
  operation. Developers may explicitly discard such errors, e.g. a failed WebSocket
  close handshake followed by local destruction. Destruction does not silently
  discard them. A resource whose release itself can fail needs an explicit
  close/release contract stating whether it remains owned on failure.
- Final memory cleanup and `defer value.destroy()` are non-fallible.

## Declaration syntax

C-family braces and expressions, with Go-like `name type` declarations.
`@attribute` is preferred over `[attribute]`; final attribute grammar is open.
Prioritize simple, readable, searchable syntax. Express secondary modes through
compiler-recognized attributes; reserve new keywords for major language features.
Declarations are public by default. An attribute on a declaration group applies
to the whole group.

- Semicolons are allowed but optional. Newline/continuation rules remain open.
- `name := expression` declares a local with an inferred type; attributes can
  precede it. Infer ownership/dependency/type qualifiers as well as the value type.
  This introduces no implicit ownership operation: `other := owner` cannot copy
  a resource-owning value, while `other := move(owner)` infers the transferred mode.
  Explicit `var name Type` remains available. Redeclaration rules remain open;
  inference does not introduce an `int` type.
- A method chain may continue on the next line beginning with `.`.
- Returning a value requires `return`; no implicit final-expression return.
  Functions without a return value can end without a `return` statement.
- Functions without fallible work need no `Result`; return an ordinary value or
  nothing according to their purpose.
- Use `this` for the receiver and `base` for the parent; no `self`/`super` aliases.
- Constructors are named `new` and invoked as `Type.new(...)`.
- Cleanup methods are named `destroy`.
- Inheritance uses `class Name: Parent, Interface1, Interface2`.
- `base.new(...)` and `base.destroy()` are explicit, optional calls; the developer
  chooses their placement. Do not insert calls or impose unconditional ordering.
  The analyzer still checks initialization and outstanding resources.

```plaintext
class MyClass: MyBaseClass, ISomething1, ISomething2 {
    func new() {
        base.new("abc")
    }

    func destroy() {
        base.destroy()
    }
}
```

```plaintext
var something int32

@private
var (
    my_var1 int64
    my_var2 uint32
    abc string
)

class MyClass {
    static var some_field int8
    var another_field uint8

    @private
    var (
        field1, field2 string
        field3 int64
    )

    static var (
        something123 SomeOtherType
    )

    @private
    func some_func(@borrow param1, param2 string) Result<@owned string> {
        // body omitted
    }
}
```

The scope of `@private`, interface declarations, detailed initialization rules,
and the remaining expression/control-flow grammar are open.

## Deferred calls, failures, and purity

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

Accepted result syntax:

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
- Optional future `@pure`: output depends only on explicit input values and the
  function has no externally observable side effects. Exclude mutable-global
  reads, clocks/randomness, I/O and caller-visible mutation. Local computation is
  allowed. This is stronger than shallow `@readonly`, independent of `@noheap`,
  and not needed for ownership checking. No implicit memoization is proposed.

### Result representation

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

### Errors and diagnostics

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

### Nullable values

- Use `null` and suffix `T?`; ordinary `T` cannot be null. Nullable declarations
  without an initializer start as null. Assign/return present values directly;
  no `Some(...)` wrapper. `Result<T?>` distinguishes failure, successful absence,
  and success with a value.
- `value?.member` returns null when the receiver is null; otherwise accesses the
  member. Evaluate the receiver once. Conditional method calls skip arguments and
  the call when absent. Existing access/ownership rules still apply. A nullable
  member remains nullable, rather than creating a second layer of nullability.
- `value ?? fallback` evaluates the fallback only when value is null.
  `slot ??= expression` evaluates the target location once and assigns only if its
  current value is null; skip the right-hand expression otherwise. `?.`, `??`, and
  `??=` test absence, not truthiness: a present false value is retained. These do
  not introduce locking or atomic initialization.
- Null operators do not unwrap results or suppress errors. Inside a result-returning
  function, lazy object initialization is
  `slot ??= UserInfo.new().return_err("creating user")`. Failure leaves the slot
  null and follows the normal error-return/cleanup path.
- Prefer implicit truthiness checks through `if value` and `if !value`. Null,
  boolean false, numeric zero, and empty strings/arrays/maps are falsy. Non-null
  object references are truthy; do not inspect their fields. Container emptiness
  uses length/count, not a scan of elements. Explicit null comparisons test presence
  alone. For nullable values, a true condition proves presence; a false condition
  may mean null or a present falsy value. In particular, `!value` does not generally
  prove that the value is safe to dereference.
- Branch checks refine access until invalidated; shared mutable fields cannot rely
  on a stale check. Null checks do not replace ownership, borrowing, or weak-access
  tokens. Nulling an owned slot must not leak its previous resource. `?.` and `??`
  do not implicitly copy or retain owned payloads.
- Nullable output formatting prints `null` for absence using ordinary typed/generic
  formatting, without reflection. Operator precedence, nullable-result method calls,
  and optional indexed-access syntax still need specification.
- For ordinary references, null can use the unused null pointer representation;
  nullable integers require presence information without sacrificing valid integer
  values. Neither requires allocating a wrapper. Other representations depend on
  their payload/ownership metadata; do not promise pointer-sized results universally.

```plaintext
func health_or_zero(@borrow player Player?) int32 {
    return player?.health ?? 0
}

func health_or_null(@borrow player Player?) int32? {
    return player?.health
}
```

## Imports and initialization

Import files, not Go-style directory packages. Imports are absolute, with aliases
and parenthesized multiline lists:

```plaintext
from root_proj.some_module import Something
from root_proj.another_module import (
    a_func as my_func, // aliasing works
    SomeOtherType,
)
```

- No relative imports or top-level script execution.
- Cyclic imports are allowed. Collect declarations before checking bodies so
  users do not need separate C/C++-style header files.
- Static fields initialize at process startup, not at first use.
- Requested ordering within import cycles: whichever is imported first from the
  main entry point initializes first. Exact traversal, transitive imports, order
  within a file, and reads of not-yet-initialized values remain open. Allowing
  declaration cycles does not itself resolve initialization dependencies.
- Exact mapping from dotted paths to `.atl` files, re-exports, and partial classes
  spanning files remain open.

## Project manifest and dependencies

An `atl.mod` file identifies the project root. Dependencies are Git hosted, with
versioned requirements and optional project-local module aliases:

```plaintext
module module_name

require github.com/username/some-lib v1.1.43 as some_lib
require something.org/x/some_lib v2.3.4 // indirect
```

- Record indirect dependencies too.
- Support repositories containing multiple projects; each required project has
  its own `atl.mod`.
- Dependency resolution, integrity/locking, default import names, and subproject
  version/tag rules remain open.

## Builds and conditional compilation

- Debug: source debugging with a PDB-like artifact that is fast to produce.
  Actual format, debugger compatibility, and incremental generation remain open.
- Release: strip all application/debug symbols. Retain the compact runtime type
  compatibility records required for checked casts; no reflection metadata.
  The request to leave literally no symbols needs a precise boundary for native
  linking: required imports/exports and execution metadata are separate from
  removable debugging information.
- Initially support only `#ifdef` and `#endif`. No general macro expansion.
  Symbol definitions, nesting, and inactive-source handling remain open. Add more
  directives only for concrete project needs.

## Concurrency and embedded systems

- Prefer explicit OS threads in the C/C++/C# style over adopting Go's scheduler.
- Runtime performance and low memory use determine the final model. Thread pools
  and other scheduling options are not yet decided; goroutines are not ruled out.
- Consider Go-like `select` if its underlying communication model is useful.
  Channels and async/task features are not committed requirements.
- Embedded use requires control over runtime facilities and memory use, not just
  desktop thread choices. TinyGo is a reference for these constraints, rather than
  a reason to reject goroutines.

Proposed checking rules:

- Mutable globals are confined to a declared execution context or held
  in synchronized storage. Arbitrary worker functions cannot directly access them.
  Startup/shutdown access and global transfer need explicit exclusive authority.
- Check thread entry arguments/captures and transitive function access contracts;
  do not attempt to enumerate thread interleavings. Thread-transferable ownership
  and concurrently shareable read access are distinct properties to verify.
- A thread using borrowed data extends the borrow through explicit completion/join,
  not merely until the spawn call returns. Reject missing joins and premature
  mutation/destruction; detached work needs ownership or another valid long lifetime.
- Mutex access requires a live access token tied to the protected data. Reject
  access after unlock and paths that forget to unlock. A mutex does not turn one
  owning resource into multiple owners. Runtime exclusion and static access checks
  complement each other; deadlocks and application ordering are not thereby solved.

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
- Allow explicit allocators and fixed-capacity storage. A possible `@noheap`
  function contract must cover callees too, including indirect calls; unknown
  allocation effects cannot silently pass as allocation-free.
- Support target memory layouts, ROM/flash constants, startup, interrupts, and
  native calling conventions without imposing desktop facilities on all targets.
- Keep fast builds viable without depending on expensive whole-program optimizer
  passes to remove unwanted runtime costs. Implement embedded backends later.

## Decisions before the first compiler

Discuss one group at a time, beginning with memory and value semantics:

1. Ownership, copying/moving, references, cleanup, and what memory mistakes the
   analyzer must reject. Include strings and resource-owning fields.
2. Essential grammar and types: initialization, literals, operators, conversions,
   nullability, arrays, functions, control flow, errors, and entry point.
3. Cross-file rules: name resolution, privacy, import cycles, startup order,
   inheritance/interfaces, partial types, and generic constraints.
4. First executable milestone: CPU/ABI, native library calls, object/executable
   output, linker, and debug information. Select a small language subset first.
5. Build workflow: dependency resolution, conditional symbols, incremental
   compilation, and which changes require rebuilding dependents.

Ownership, lifetime, and concurrency contracts must be designed together. Runtime
implementations and broader library features can follow the first native programs.

# Ownership and access

## Ownership

Use one owner per resource, borrowed access tied to an owner/access token, and
explicit mechanisms for persistent references. Check functions against contracts.

- `@owned`: responsibility for a resource. Resource-owning values cannot be copied
  by ordinary assignment. Resource-free values are copyable unless marked `@no_copy`.
- Parameters of classes, strings, containers, and resource-owning structs default
  to readonly borrowing. Scalars and plain self-contained resource-free structs
  use value copies. Explicit `@borrow` can avoid copying a large plain value;
  `@borrow_mut` requests exclusive mutable access and `@owned` receives ownership.
  Defaults follow type categories, not size-based optimization guesses.
- A call can borrow disjoint ranges of the same array or slice, including
  writable ones. For example, after `cut <= data.len` the call
  `process(data[..cut], data[cut..])` needs no copy or runtime overlap check.
  The compiler compares the endpoints as evaluated for each argument.
  Two independent views can have different origins even at the same index.
  Nested fields, constant positions in fixed arrays and separate SoA columns
  can be borrowed independently. Borrowing an entire parent covers all children.
- Local `:=` preserves modes and dependencies already declared by its initializer;
  repeating the attribute is optional. Explicit annotations can document/check the
  mode but cannot silently change ownership. Resource-free copies/static literals
  need no `@owned`. Establishing a new borrowed alias from an owner still requires
  an explicit mode, such as `@borrow view := text`.
- `var text @owned string` starts as an empty owner with no allocation.
  A generic `var item @owned T` uses the element default for plain values.
  Types that need construction still require an initializer.
- `move(value)`: explicitly transfer ownership, invalidating the source until it
  is reinitialized. Moving a heap object's owner need not move the heap object.
  Return positions transfer eligible owned locals/parameters and owned result
  payloads according to the return contract without requiring `move(...)`.
  This never acquires ownership from a borrow or cancels pending deferred cleanup.
  Local transfers such as `config := move(result.value)` remain explicit.
- `@owned(this) func take_string() @owned string` consumes its receiver.
  Call it with `move(buffer).take_string()`. The method must transfer or
  destroy `this` on every exit. Evaluate fallible arguments before the move.
- `from std.memory.ownership import swap_storage` exchanges two disjoint
  writable values of the same type. Retained borrows follow their owners.
  The compiler checks both new cleanup orders before allowing the swap.
- `@borrow` parameter: temporary readonly access at the borrowed level.
  `@borrow_mut`: temporary exclusive write access at that level. Neither
  recursively qualifies descendants or transfers cleanup responsibility.
- A parameter such as `item bytes?` can borrow an `@owned bytes?` field.
  An empty buffer stays distinct from `null`. If a returned view depends
  on `item`, the field cannot be replaced until the view's last use.
- A return type like `Result<@borrow_mut(this) T>` or `@borrow_mut(items) T`
  ties a writable place to a mutable receiver or parameter. An inferred local
  keeps that borrow. With a plain value, `var copy T = expression` requests
  a copy. The original storage stays exclusively borrowed through last use.
- Ordinary parameter borrows cannot escape their call. Longer-lived borrows need
  an explicit contract connecting their validity to a live owner or access token.
  Forwarding temporary borrows is allowed. Read borrows can coexist; a mutable
  borrow excludes competing access to the protected storage at its level.
- `value.destroy()` consumes the owner. Every destructor declares `@no_heap`
  and returns nothing. The compiler checks calls, deferred work and cleanup of
  nested owners. Freeing storage and waiting for a job to release a borrow
  are allowed. Put fallible work such as flushing in an explicit `close()`
  or `finish()` that can report an error.
- Reject subsequent use, double destruction, and overwriting a live owner.
- Every normal scope exit must release or transfer its outstanding resources,
  including explicitly deferred cleanup. All branches/loops must satisfy this;
  unsupported or unprovable cases are errors. Error returns are normal exits too.

```plaintext
func use_buffer() Result {
    first := Buffer.new(1024)?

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

## Unsafe blocks

Import `std.raw` to access low-level operations. Calls require a lexical
`unsafe` block, including calls through aliases or re-exports. A block
ends its local lifetimes and runs its defers on every exit. Calling a
function from it gives that function no additional permissions.

```atl
import std.raw

@no_heap
func replace_word(@borrow_mut word uint32, value uint32) uint32 {
	unsafe {
		ptr := raw.address(word)
		old := raw.load<uint32>(ptr)
		raw.store(ptr, value)
		return old
	}
}
```

The caller guarantees valid storage, bounds, representation, lifetime
and exclusive writes. An address does not pin its owner. An unsafe block
keeps ordinary ownership, error handling and effect checks in force.
`std.raw` documents each operation's requirements.

`raw.put<T>(slot, owner)` transfers one owner into empty aligned storage.
`raw.take<T>(slot)` recovers it. Keep every dependency alive and consume
each owner exactly once. A stored class occupies one pointer.
`raw.borrow<T>(owner, slot)` and `raw.borrow_mut<T>(owner, slot)` tie
access to that owner. A write needs exclusive access to the whole slot.

## Preventing implicit copies

`@no_copy` on a struct, class or oneof rejects implicit duplication at compile
time. It follows inline fields, variants, arrays and nullable values through
generic specialization. Reading a scalar field is fine. A class parameter
already borrows a pointer to the object.

An automatic `@no_copy` struct can hold an exclusive slice or interface
in a `@required @borrow_mut` field. Initialize it from writable storage.
The struct keeps that storage borrowed for its scope and can write
through the field. The field cannot be rebound.

```atl
@no_copy
struct Page {
	var block uint8[4096]
}

@pure
func inspect(@borrow page Page) usize {
	return page.block.len
}

func enqueue(@borrow_mut pages List<Page>) Result {
	var page Page
	_ = inspect(page)
	pages.append(move(page))?
	@borrow first := pages.at(0)?
	_ = inspect(first)
}
```

`copy := page`, `pages.append(page)` and `pages.extend(other)` would copy
existing pages. Use a borrow, construct a new value or explicitly transfer a
whole local with `move`. The source becomes unavailable. Moves and container
growth can relocate storage. The attribute adds no runtime state.

## Return ownership and dependencies

- Annotate return types with ownership/access modes: `@owned T`, `@borrow T`,
  or inside a result, e.g. `Result<@owned string>` for an owned success payload.
- `@borrow(source) T` names the possible origins of a returned view. Use
  `@depends(source)` on constructors and factories that return an owner
  retaining borrowed data. Both contracts are checked at compile time.
- A source can name a parameter, `this`, or a readonly borrowed string or
  slice such as `this.input` or `source.data`. Borrowing the field's data lets a copied cursor
  advance or leave scope. Borrowing an inline array requires the receiver
  itself to stay alive. If several inputs could supply a field, all those
  inputs must remain valid.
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

## Readonly access, immutable data, and results

Accepted syntax direction:

```plaintext
func something() Result<@owned @immutable SomeType> {
    // body omitted
}
```

- Qualify types, including generic arguments, with `@immutable`; do not add a
  separate declaration-level form or `@immutable_return`. Scalars such as `int32`
  need no such qualification.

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
  governed by their own access qualifiers. Only the declaring type's
  constructor can explicitly initialize a readonly instance field, at most
  once on each path. A declaration initializer counts. With `@required`,
  every successful path must initialize it exactly once.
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
var catalog @immutable Catalog = Catalog.new()?
catalog.something = other_value          // error at the catalog level
catalog.something.deeper_level = 120     // governed by the deeper field/type
```

# Lifetimes and allocation

## Persistent references

Import `Shared` from `std.memory.shared` and `Tracked` or `Weak` from
`std.memory.tracked`.
Handles use ordinary `scoped`, `pending` and `destroy()` rules.

- `Shared<T>.adopt(move(item))?` takes ownership. `retain()` creates another
  owner. The last owner destroys the target. `value()` borrows it.
- `Tracked<T>.adopt(move(item))?` creates a unique owner. `weak()?` creates
  a `Weak<T>` link. Destroying the owner closes access immediately, even
  when a reader or writer on the same thread still has the target pinned.
- `read()` and `write()` acquire a guard without waiting. Multiple readers
  can coexist. A writer needs exclusive access. Conflicts return
  `CommonError.Busy` and a closed target returns `CommonError.NotFound`.
  Only a successful acquisition creates a cleanup obligation.

```atl
from std.memory.tracked import Weak

@no_heap
func update(link Weak<Scene>) Result {
	scoped access := link.write()?
	access.value().advance()
}
```

Only adopted objects have control metadata. Weak links keep metadata
alive without keeping the object alive. External borrow dependencies stay
attached to handles and access tokens. No global registration is needed.

## Declared lifetime dependencies

- `@static message string` borrows read-only storage for the life of the
  program. A string literal, a `const` string, `type_name<T>()` or another
  `@static` parameter works. A local copy can have a stack descriptor even
  when its bytes are static. A readonly global array also has stable storage.
  Callbacks and interface methods must match the restriction.

- `@depends(source, symbols)` on a constructor or factory permits the
  returned owner to retain those borrows. Persistent borrowed fields are
  readonly. `@borrow(left, right)` on a return lists its possible origins.
- `@required @readonly @borrow var items List<int32>` in a view stores a
  shared reference to the owning struct. Copies keep the same owner
  borrowed. Use `@borrow(view.items)` for a result derived from that field.
  A temporary owner cannot initialize the field.
- `struct Table<@borrow T BorrowDescriptor>` stores readonly descriptors.
  Use `Table<string>` with no ownership marker. The storage can outlive a
  copied descriptor, but never its source. An owning table with this parameter
  cannot satisfy `SelfContained` or `Transferable`.
- `@retains(destination, input)` declares a mutating helper that can store
  an input in a parameter or `this`. Its caller must keep the sources alive.
- `@releases(this)` or `@releases(parameter)` promises that a mutating void
  call releases all retained borrows. Every return must prove this, including
  every retaining field of a structural owner. Only opaque storage managers
  need `unsafe { raw.release_borrows(this) }` after emptying their slots.
  The allocation and its allocator loan remain live.
- The compiler combines dependencies across moves, containers, branches,
  returned owners and payloads. Removing an element preserves its dependencies
  on both the result and the remaining list. Clearing a whole list releases
  its requirements. Swapping lists exchanges their requirements.
- Destroy dependents before their sources. Register source cleanup first
  when using `defer`. Diagnostics show a possible path through owners.

```atl
class Strategy {
	@readonly @borrow var catalog Catalog

	@depends(source) @no_heap
	func new(source Catalog) {
		this.catalog = source
	}
}
```

## Generational handles

`Pool<T>` in `std.collections.pool` stores values densely. `add(value)?`
returns a copyable `Handle<T>`. Use `pool[id]?` to read and `pool.edit(id)?`
to borrow mutably. `take(id)?` transfers the value, `remove(id)?` drops it.
A lookup after removal or in another pool returns `CommonError.NotFound`.
Each pool uses a process-local ID. An exhausted generation retires its
slot. Store handles for cyclic links, and keep direct borrows short.

## Allocation and destruction

- An owning data struct without custom lifetime methods gets `new()` and
  `destroy()` when every field has a valid default initialization and every
  owned field has known cleanup. Initialize in declaration order. On failure,
  release only completed fields in reverse order. Destruction releases all
  owned fields in reverse order, including fields omitted from every codec.
  Keep explicit methods for custom invariants. The caller still transfers or
  destroys the owner, e.g. `scoped player := Player.new()?`.
- A struct with `destroy` but no `new` can build an owner with a literal
  inside its own methods, e.g. `static func issue(n int32) @owned Ticket => Ticket{id: n}`.
  Callers must use a factory. Required fields and defaults still apply.
  Borrowed or owning fields need an explicit constructor.
- `Type.new(...)` always produces `Result<T, CommonError>`, even for an
  infallible body. `T` is the constructed type with its ownership mode,
  e.g. `@owned Player` for a class. `base.new(...)` initializes the existing
  object and produces `Result<void, CommonError>`.
- Falling through or a bare `return` completes initialization. Reject returning
  a value. Only `CommonError` can escape via `?` or `return_err`. Handle other
  failures explicitly inside the constructor, even if a conversion exists.
  Use a static factory for work exposing a domain error, e.g.
  `static func connect(host string) Result<@owned Connection, ConnectionError>`.
- Construction obtains storage through the selected allocator; final destruction
  returns it through the matching deallocator after resource cleanup. Base
  construction/cleanup uses the existing allocation and never allocates/frees it
  again.
- Polymorphic ownership allows transferring a derived owner into a
  base owner, including `children.append(Sprite2D.new()?)?` for
  `List<@owned Node>`. Preserve the concrete type and allocator. Destruction
  through the base owner uses per-class metadata to start at the concrete
  destructor, runs each parent cleanup once and releases the allocation once.
  This also applies when insertion fails after consuming the owner.
- Treat allocation/deallocation as a matching pair, including allocator instance
  and allocation layout. Moving, returning, or sharing an owner must preserve this
  association. Selecting another default must not change how existing objects free.
- Stateful allocators must outlive outstanding allocations and any tracking/control
  records allocated from them. A pool cannot reset/free storage still in use.
- Per-object selection concerns that allocation, not all allocations in the
  constructor or descendant objects. Pass an allocator explicitly when a container
  or factory should use it internally.

A fixed-capacity `Arena` allocates one buffer. Each object starts at an 8-byte
boundary. Construction failure restores the cursor. Destruction runs the class
cleanup, and `reset()` reclaims all bytes once no objects remain. `used()` and
`capacity` report byte counts. Exhaustion returns `CommonError.OutOfMemory`.

```atl
from std.memory.arena import Arena

func run_scene() Result {
	scoped pool := Arena.new(4096)?
	@allocator(pool)
	scoped player := Player.new()?
}
```

- Apply `@allocator(pool)` to a direct class initializer. A factory can return
  that owner by declaring the same attribute and taking `@borrow_mut pool Arena`.
  The compiler tracks the allocator alongside the other dependencies.

Any local mutable struct or class can supply the two public, nonvirtual
methods below. `@allocator` binds the owner to that instance at compile time.
Keep every successful reservation stable, exclusive and suitably aligned.

```text
@unsafe func allocate(size, alignment usize) usize
@unsafe func deallocate(address usize, failed bool)
```

Zero means allocation failed and no reservation exists. On success ATL zeros
the storage and initializes the object. It returns the same address exactly
once, with `failed` true after constructor failure or false after destruction.
Both calls count toward the caller's effects, including `@no_heap`.

### Initialization and failure cleanup

- Success must initialize all required fields and transfer their resource
  obligations to the completed object. Failure publishes no object.
- `@required` on an instance field requires explicit initialization even
  when the type has a default. For example, `@required var health int32`
  accepts `this.health = 0`. On every path, initialize it before borrowing
  the whole receiver or successfully completing its declaring layer.
  An implicit default cannot satisfy `@required`. Check this statically.
- On constructor failure, use `pending this.field = ...` or explicit cleanup
  for resources acquired in the current body. Reject error exits that leave
  resources outstanding. Never call the failed layer's `destroy()`. The compiler
  destroys completed parent layers in reverse order after the failed
  layer's local cleanup.
  Reject manual `@on_error defer base.destroy()`. Release the allocation once
  after cleanup.

### Publishing the receiver

Keep `this` private to the construction or destruction operation, including
all base layers, deferred calls and failure cleanup. Even after the last
field is initialized, a constructor cannot register the receiver in a pool,
store it globally or install a callback that retains it. The same restriction
applies during destruction. Check aliases and borrows derived from `this`
through helpers. Reject calls when the compiler cannot rule out an escape.

Temporary borrows are allowed while the receiver is available and the
borrow stays local to the operation. The caller or a factory can register
the completed object after `Type.new(...)?` succeeds. There is no
`@on_success defer` hook. Persistent self-references remain unsupported.
`unsafe` grants no exception to these rules.

### Destruction error policy

- `@no_heap func destroy()` consumes the owner and returns no result.
  Cleanup must work even after an allocation failure. Calls from cleanup
  participate in [stack verification](../compiler/stack.md). For recursively
  owned records the compiler can traverse structural field cleanup
  iteratively. Custom recursive work still needs a bound.
- A conforming allocator
  must accept deallocation of its valid live allocations without a recoverable
  failure. Unexpected failure to uphold that contract is a fatal runtime/allocator
  fault. The partially destroyed object cannot be reused.
- Fallible work such as saving, flushing, or committing has a separate `Result`
  operation. Developers may explicitly discard such errors, e.g. a failed WebSocket
  close handshake followed by local destruction. Destruction does not silently
  discard them. A resource whose release itself can fail needs an explicit
  close/release contract stating whether it remains owned on failure.
- Final memory cleanup and `defer value.destroy()` are non-fallible.

# Lifetimes and allocation

## Persistent references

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

## Declared lifetime dependencies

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

## Allocation and destruction

Accepted direction:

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
  again. Parent calls remain explicit and optional, subject to resource checks.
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
cleanup, and `reset()` reclaims all bytes once no objects remain. `used` and
`capacity` report byte counts. Exhaustion returns `CommonError.OutOfMemory`.

```atl
func run_scene() Result {
    pool := Arena.new(4096)?
    defer pool.destroy()
    @allocator(pool)
    player := Player.new()?
    defer player.destroy()
}
```

- Apply `@allocator(pool)` to a direct class initializer. A factory can return
  that owner by declaring the same attribute and taking `@borrow_mut pool Arena`.
  The compiler tracks one retained dependency per owner.
- Success must initialize all required fields and transfer their resource
  obligations to the completed object. Failure publishes no object.
- On constructor failure, explicitly registered cleanup releases acquired resources
  before `.new()` frees the enclosing raw allocation through its matching allocator.
  Use `@on_error defer` or explicit cleanup branches. Reject error exits that leave
  acquired resources outstanding. Never automatically call the whole object's
  `destroy()` on a partially initialized instance.
- User-defined allocators and replacing the process default remain open.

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

# Declaration syntax

C-family braces and expressions, with Go-like `name type` declarations.
Use `@name` for attributes. Imported metadata attributes take named constant
arguments. Language attributes keep their own grammar, e.g. `@depends(target)`.
Reserve new keywords for major language features.
Declarations are public by default. An attribute on a declaration group applies
to the whole group.

- Semicolons are allowed but optional. Newline/continuation rules remain open.
- `name := expression` declares a local with an inferred type; attributes can
  precede it. Infer ownership/dependency/type qualifiers as well as the value type.
  This introduces no implicit ownership operation: `other := owner` cannot copy
  a resource-owning value, while `other := move(owner)` infers the transferred mode.
  Use `var x, y int64` for default values, or `var (...)` for a group with separate
  initializers. Redeclaration rules remain open;
  inference does not introduce an `int` type.
- Trailing parameters can have literal, enum or null defaults, e.g.
  `func save(path Path, sync bool = false)`. Write `save(file)` or
  `save(file, sync: true)`. Positional arguments come first. Named arguments
  can follow in any order. Evaluation follows the call's written order.
  Names and defaults come from the declared signature, including interfaces.
- A method chain may continue on the next line beginning with `.`.
- Returning a value requires `return`; no implicit final-expression return.
  Functions without a return value can end without a `return` statement.
- Functions without fallible work need no `Result`; return an ordinary value or
  nothing according to their purpose.
- Use `this` for the receiver and `base` for the parent; no `self`/`super` aliases.
- Declare constructors as `func new(...)` with no return type. Call them
  with `Type.new(...)?` to propagate construction failure.
- Cleanup methods are named `destroy`.
- Inheritance uses `class Name: Parent, Interface1, Interface2`.
- A derived class can borrow its parent and use inherited fields and methods.
  Methods are direct unless called through an interface. Parent classes must
  be non-generic. A derived class can be generic.
- A class that omits `new` forwards its parent's constructor arguments and
  dependencies. If `Parent.new(id int32)` requires an ID, `Child.new(12)?`
  constructs a child and `Child.new()?` fails to compile. An omitted `destroy`
  likewise uses the parent's cleanup. Both run on the same allocation.
- A class adding owned fields must declare its own `new` and `destroy`.
  In explicit methods, call `base.new(...)?` to initialize a required parent
  and `base.destroy()` to release it. Use `@on_error defer base.destroy()`
  if later work can fail. Even an implicit default base constructor takes `?`.

```plaintext
class MyClass: MyBaseClass, ISomething1, ISomething2 {
    func new() {
        base.new("abc")?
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

## Integer enums

An enum uses `int32` by default. A declared integer width applies to explicit
values and implicit increments. The compiler resolves members and methods
statically. At runtime each value is just its backing integer. An instance
method receives that integer by value as its immutable receiver.

```atl
enum State: uint8 {
    @default
    idle = 1
    waiting = 5
    ready

    func usable() bool {
        return this == ready
    }
}

var initial State            // State.idle
same := State.new()?         // State.idle
decoded := State.new(code)?  // accepts 1, 5 or 6
```

- At most one member can have `@default`. Both `var initial State` and
  `State.new()` require it at compile time, even when a member has value
  zero. The former initializes directly and the latter returns a successful
  `Result<State>`. `State?` still defaults to `null`.
- Built-in `State.new(value)` returns `Result<State>`. Apply the backing
  integer's conversion rules first. `State.new(257)` fails to compile because
  257 cannot fit in `uint8`. `State.new(unchecked(uint8(257)))?` explicitly
  wraps to 1 and succeeds. Enum authors can override the integer constructor.
- Coalesce consecutive member values into ranges once per declaration.
  Compare the input's proven ranges with these ranges. Reject impossible
  inputs such as `State.new(7)?` at compile time. Elide the check if every
  possible input is valid. Otherwise check membership at runtime and return
  `CommonError.InvalidValue` for a gap. Invalid input never selects the default.
- Protobuf decoding rejects unknown enum numbers, including in repeated
  fields. A present invalid value fails decoding even if a default exists.

## Bitflags

`bitflags` declares a distinct set of bits stored in one unsigned integer.
The backing width defaults to `uint32`. Choose an explicit width for a wire
format or ABI. No import is required.

```atl
bitflags RenderOptions: uint32 {
    None = 0
    Shadows = 0x00000001
    Reflections
    Lighting = Shadows | Reflections
    HDR = 0x00000100
    Bloom
    DebugGeometry = 0x80000000
}

options := RenderOptions.new(0x80000103)?
if options.has(RenderOptions.Lighting) {
    options |= RenderOptions.Bloom
}
```

- A new nonzero numeric flag must be a single unused bit. An implicit flag
  starts at 1 or takes the next bit above the highest declared bit. Reject
  overflow. Spell aliases and combinations using earlier names and `|`.
  A single optional zero name denotes the empty set. Zero is always the
  default, even without a name.
- The known mask is the union of the declared bits. Gaps stay zero.
  `RenderOptions` has mask `0x80000303`. `RenderOptions.new(value)` returns
  `Result<RenderOptions>`. Require a lossless conversion to the backing
  width and reject `(value & ~known_mask) != 0`.
  Reject proven invalid inputs at compile time. Dynamic unknown bits return
  `CommonError.InvalidValue`. Reject unknown bits during decoding.
  Extract the raw value with `uint32(options)`.
- Use `|`, `&`, `^`, their compound assignments and equality only between
  values of the same flag type. `~x` flips only known bits. No arithmetic,
  ordering or implicit mixing with integers. An empty set is falsy.
- `x.has(mask)` requires every requested bit. `x.has_any(mask)` requires at
  least one. For an empty mask these return true and false respectively.
  `x.without(mask)` returns `x & ~mask` without modifying `x`.

## Generics

Generic functions, structs and classes specialize for plain values and strings.
A direct `if T is string` selects a branch at specialization time. In generic
storage, `@owned T` owns strings and stores plain values inline. A return
of `@borrow(this) T` borrows text and copies plain values.
Prefer `identity(x)` when the arguments determine the types. Write
`identity<uint8>(1)` to select a width explicitly.

### Explicit phantom parameters

```atl
from std.attributes import phantom

struct Handle<@phantom T> {
    var id uint64
}
```

An unused ordinary record type parameter is a compile error. Mark it
`@phantom` to distinguish types without storing a value. The declaration
body cannot reference that parameter, including in fields, method
signatures or `if T is Texture`. Remove `@phantom` to use it normally.

`Handle<Texture>` and `Handle<Mesh>` remain distinct through type checking.
The compiler can share their layout and methods that only access fields.
No tag, storage or runtime type check is added. An attribute declaration may be
passed as a phantom argument. It still cannot be stored or constructed.

## Nullable values

- Use `null` and suffix `T?`; ordinary `T` cannot be null. Nullable declarations
  without an initializer start as null. Assign/return present values directly;
  no `Some(...)` wrapper. `Result<T?>` distinguishes failure, successful absence,
  and success with a value.
- `if x := nullable` binds the payload in the true branch, including zero,
  false and empty values. `for x := next()` repeats until the first null.
  Use `next()?` for a producer returning `Result<T?>`.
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
  `slot ??= UserInfo.new()?`. Failure leaves the slot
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

# Declaration syntax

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
  Use `var x, y int64` for zero values, or `var (...)` for a group with separate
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
- Constructors are named `new` and invoked as `Type.new(...)`.
- Cleanup methods are named `destroy`.
- Inheritance uses `class Name: Parent, Interface1, Interface2`.
- A derived class can borrow its parent and use inherited fields and methods.
  Methods are direct unless called through an interface. Parent classes must
  be non-generic. A derived class can be generic.
- Place `base.new(...)` and `base.destroy()` explicitly. Required parent fields
  must be initialized, and parent resources released on every relevant exit.
  Use `base.new(...)?` for a fallible parent and `@on_error defer base.destroy()`
  if later work can fail.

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

## Enums and generics

An enum uses `int32` by default. A declared integer width applies to explicit
values and implicit increments. Enum methods receive an immutable value.

```atl
enum State: uint8 {
    idle, waiting = 5, ready

    func usable() bool {
        return this == ready
    }
}
```

Generic functions, structs and classes specialize for plain values and strings.
A direct `if T is string` selects a branch at specialization time. In generic
storage, `@owned T` owns strings and stores plain values inline. A return
of `@borrow(this) T` borrows text and copies plain values.
Prefer `identity(x)` when the arguments determine the types. Write
`identity<uint8>(1)` to select a width explicitly.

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

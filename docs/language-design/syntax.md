# Declaration syntax

C-family braces and expressions, with Go-like `name type` declarations.
Use `@name` for attributes. Imported metadata attributes take named constant
arguments. Language attributes keep their own grammar, e.g. `@depends(target)`.
Reserve new keywords for major language features.
Declarations are public by default. An attribute on a declaration group applies
to the whole group.

- Top-level `@private` declarations are file-local. On members, `@private`
  restricts access to the declaring type, including other instances of it.
  `@internal` allows access from the declaring file. `@protected @internal`
  allows either descendant access or same-file access.
- Semicolons are allowed but optional. Newline/continuation rules remain open.
- `name := expression` declares a local with an inferred type; attributes can
  precede it. Infer ownership/dependency/type qualifiers as well as the value type.
  This introduces no implicit ownership operation: `other := owner` cannot copy
  a resource-owning value, while `other := move(owner)` infers the transferred mode.
  Use `var x, y int64` for default values, or `var (...)` for a group with separate
  initializers. Inference does not introduce an `int` type.
- Names cannot hide visible declarations. This includes imports, parameters,
  type parameters, loop variables, pattern bindings and file declarations
  written later. Use `as` on imports. Disjoint blocks can reuse a name.
- Reserve keywords, built-in types and built-in functions for the language.
  Members, variants and named payloads follow the same rule. A member
  cannot reuse a visible file declaration or import alias. Method parameters
  cannot reuse a field name, including in constructors and static methods.
  This includes visible inherited fields. Write `this.id = initial_id`.
  Unrelated types can both define `view`.
- A function or method can use `=>` for a single expression, including a
  multiline `switch`. `@pure func twice(n byte) uint16 => uint16(n) * 2`
  means `{ return uint16(n) * 2 }`. An enum constructor returns the enum
  implicitly. Other functions without a result type require an expression
  that produces no value. Use a block for statements.
- Trailing parameters can have literal, enum or null defaults, e.g.
  `func save(path Path, sync bool = false)`. Write `save(file)` or
  `save(file, sync: true)`. Positional arguments come first. Named arguments
  can follow in any order. Evaluation follows the call's written order.
  Overrides, traversal extensions and interface implementations must repeat
  parameter names in order and explicitly repeat every default. Adding,
  omitting or changing a default is an error. Compare typed values, so
  `7` and `0x07` match, as do equivalent string escapes. Floating-point
  defaults must have identical bits, including the sign of zero.
  The caller supplies omitted arguments before dispatch. Defaults add no
  runtime metadata. Parameter names exist only at compile time and in debug symbols.
- A method chain may continue on the next line beginning with `.`.
- Returning a value requires `return`; no implicit final-expression return.
  Functions without a return value can end without a `return` statement.
- Functions without fallible work need no `Result`; return an ordinary value or
  nothing according to their purpose.
- Use `this` for the receiver and `base` for the parent; no `self`/`super` aliases.
- Declare constructors as `func new(...)` with no return type. Call them
  with `Type.new(...)?` to propagate construction failure.
- Cleanup methods are named `destroy`.
- No function, method or constructor overloading. Use named static factories
  for alternative construction paths. Use explicit methods for computed
  reads and writes. Field syntax has no user-defined getters or setters.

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

## Variadic calls

```atl
@pure
func sum(@vararg values int32[]) Result<int32> {
	var total int32
	for value in values {
		total = checked(total + value)?
	}
	return total
}

@pure
func sum_twice(numbers int32[]) Result<int32> {
	first := sum(1, 2, 3)?
	second := sum(values: numbers)?
	return checked(first + second)
}
```

Use one trailing readonly slice of copyable values or borrowed strings.
Positional entries are evaluated once in source order in the caller's frame.
Pass a named slice to forward existing storage without copying its elements.
The callee cannot retain the slice. A deferred call keeps borrowed strings
live until its block exits. Native C bindings declare individual promoted
arguments as described in the interop rules.

Use `@each` on a unary function or method to make one call per argument.
The receiver is evaluated once. Each positional argument is evaluated
immediately before its call, with separate type inference. Explicit type
arguments apply to every call.

```atl
from std.generics import Integer

@each(between: comma, after: newline) @no_heap
func emit<T Integer>(value T) => print(value)

@no_heap
func comma() => print(", ")

@no_heap
func newline() => println()

emit(byte(5), int64(-2)) // 5, -2 followed by a newline
emit()                   // just a newline
```

Both hooks are optional zero-argument functions or methods on the same
receiver, resolved where `@each` is declared. `between` runs before the
next argument is evaluated. `after` runs once on success, even with no
arguments. An empty call needs explicit type arguments if the result
depends on them.

Return void or a `Result` without a success value. Hooks return void or
that same `Result`. The first error skips all later expressions and hooks.
Ownership must agree on both paths. A unary callback or interface cannot
discard an `after` hook. For a deferred void call, ATL captures all arguments
first and schedules the sequence only if capture succeeds.

## Class inheritance

`class Name: Parent, Interface1, Interface2` has one class parent. A derived
class can borrow its parent and use accessible inherited fields and methods.
A parent can take concrete or forwarded type arguments, e.g.
`class HealthComponent: Component<int64>` or
`class NetworkComponent<T>: Component<T>`. Share virtual method code across
specializations when layout, calling convention and behavior permit it.
Distinct concrete types retain distinct identities.

- `@abstract` classes cannot be instantiated. An abstract instance method
  has no body. Every concrete descendant must have an implementation through
  an explicit `@override`, possibly inherited from an intermediate class.
- `@sealed` applies only to a class and forbids deriving from it. A class
  cannot be both abstract and sealed.
- A `@synchronized` class keeps its own locking policy. It cannot inherit
  from another class, have subclasses or declare virtual or traversal methods.
- Ordinary class methods use direct calls. `@virtual` permits overriding.
  `@protected` grants access without making a method virtual. A descendant
  can access a protected instance member through `this`, `base` or a receiver
  statically typed as that descendant or one of its subclasses. A `Player`
  inheriting `Node` cannot access it through an arbitrary `Node` parameter.
  Private methods cannot be virtual or overridden. No hiding or redeclaring
  inherited names, even private ones.
- Each override requires `@override`. Match the method name, parameter count,
  order, names and types, return type (including the error type), visibility,
  receiver mutability, ownership and borrow modes, lifetime dependencies and
  explicit effects such as `@pure` and `@no_heap`. No covariant returns.
  Generic virtual and abstract methods also require equivalent bounds.
  An override may rename method type parameters. A call chooses the type
  arguments statically and the receiver implementation dynamically.
- Virtual dispatch selects one implementation. Only an explicit
  `base.method(...)` calls the inherited implementation directly.
  Reject `@inline` on virtual methods and overrides. The optimizer can still
  replace a call with a direct call and inline it when the target is proven.

### Construction and destruction

Constructors and destructors are outside ordinary virtual dispatch. A derived
class can omit either method independently when the compiler proves its own
fields need no custom work for that phase. An implicit constructor forwards
the parent parameters, defaults and dependencies. An implicit destructor
continues parent cleanup. Classes adding owned resources require both methods.
The automatic lifecycle rules for owning data structs remain separate.

Constructors can restrict access. A private constructor permits a factory
inside its type and prevents derivation. A protected constructor allows
base initialization by descendants. An internal constructor permits callers
in the same file. Combined access works as for methods. Implicit forwarding
must preserve these restrictions. Destructors are always public.

```atl
class Parent {
	var id uint8

	@no_heap
	func new(initial_id uint8) {
		this.id = initial_id
	}

	@protected @virtual
	func update() {}
}

class PlainChild: Parent {
	var score int64
}

@sealed
class Child: Parent {
	var data bytes

	@no_heap
	func new(initial_id uint8): base.new(checked(initial_id + 1)?)? {
		this.data = bytes.new()?
	}

	@no_heap
	func destroy() {
		defer base.destroy()
		this.data.destroy()
	}

	@protected @override
	func update() {
		base.update()
	}
}
```

`PlainChild.new(12)?` forwards the required ID. Reject `PlainChild.new()?`.
An explicit derived constructor must include the `: base.new(...)?` clause,
even for an implicit parent constructor. Arguments can use constructor
parameters, constants and accessible functions. They cannot access `this`
or its members before the parent is initialized. Reject `this.new(...)` and
`base.new(...)` in method bodies. Argument failure skips both bodies. Parent
failure skips the child body.

An explicit derived destructor must run `base.destroy()` exactly once after
all child cleanup on every exit. Call it last or register it first with
`defer` in the outer body. There is no destructor clause.

During construction and destruction the current object's dynamic type is
the active class layer. This governs `is`, `as`, interface calls, virtual
calls and traversal in both directions. A parent constructor or destructor
cannot downcast to a child. Reject dispatch unless the compiler can prove
the target or traversal sequence valid for that layer and the available
state. Track the receiver through helpers and aliases. Calls on independent,
fully constructed objects are unaffected.

### Traversal methods

Declare a `@traversal` method at the root and use `@extend_traversal` with
the same signature in participating descendants. Intermediate classes may
skip it. Evaluate the receiver and arguments once. Each participating body
gets the original by-value arguments, including on a deferred call. Borrowed
arguments refer to the same storage across participants.

```atl
class Node {
	@traversal @no_heap
	func notification(what NotificationType) {
		// Node work
	}
}

class Sprite: Node {
	@extend_traversal @no_heap
	func notification(what NotificationType) {
		// Sprite work
	}
}

@no_heap
func notify(@borrow_mut sprite Sprite, what NotificationType) {
	sprite.notification(what)         // Node, then Sprite
	sprite.notification.reverse(what) // Sprite, then Node
}
```

Each body returns void, handles its own failures and finishes its deferred
cleanup before the next body. A bare `return` exits only that participant.
A traversal cannot consume an argument or copy a `@no_copy` value.
Use an ordinary method to invoke the traversal through an interface. An
interface slot selects one method and cannot name a traversal directly.
Reject explicit `base.notification(...)` calls for that traversal. Other
base methods remain accessible. Diagnostic suppression cannot enable
duplicate calls.

A traversal cannot directly forward the same unchanged arguments to
itself on `this`, including via `.reverse(...)`. Nested events such as
`EnterTree` triggering `EnterWorld` are allowed. A reachable cycle through
other events, callbacks or objects must pass the ordinary
[recursion proof](../compiler/stack.md#recursion).

Use immutable per-class metadata and shared dispatch code without allocating
or registering handlers per instance.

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

	@pure
	func usable() bool => this == ready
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
  ordering or implicit mixing with integers. Test individual bits with `.has_any(mask)`.
- `x.has(mask)` requires every requested bit. `x.has_any(mask)` requires at
  least one. For an empty mask these return true and false respectively.
  `x.without(mask)` returns `x & ~mask` without modifying `x`.

Import `BitFlags` to use the same methods and operators in generic code.
Every flag set keeps its own type, including the mask for `~`. In an enum or
bitflags method, `Self` names that type.

```atl
from std.generics import BitFlags

@pure
func missing<F BitFlags>(options, required F) F => required.without(options)
```

## Generics

Declare a bound for every type parameter, including on `oneof` and
`interface`. Import `Any` from `std.generics` when no operations are needed.
Use `&` for all requirements and `|` for alternatives. `&` binds more
tightly. Only operations common to every alternative are available.

`T Integer?` requires an optional with an integer payload. Use
`T Integer | Integer?` to accept both forms. The same syntax works
in a type test such as `if T is Integer?`. It selects a specialization
even when the optional is empty.

Prefer descriptive aliases for long or repeated bounds. Keep a local
alias private and near the type it describes.

```atl
from std.generics import Copyable, Default, Plain, smallest_typeof

@private type StoredValue = Plain & Copyable & Default

struct Buffer<T StoredValue, const CAP usize> {
	type Count = smallest_typeof(CAP)

	var items T[CAP]
	var used Count
}
```

Name constant parameters in uppercase and declare their value type.
`CAP` retains its declared type in expressions. The compile-time function
`smallest_typeof` takes a compile-time expression in a file or member
alias, for example `type Offset = smallest_typeof(page_size - 1)`.
For a nonnegative integer
it selects the smallest unsigned type holding zero through the value,
inclusive. A capacity of 256 requires `uint16`. Negative integers select
signed storage. Boolean and enum constants retain their declared type.

Generic functions, structs and classes specialize for values and owners.
A direct `if T is string` tests a concrete type at specialization time.
`if T is Plain` and `if T is Owned` use constraints imported from `std.generics`.
A plain value can still forbid copying. Use an alias for `Plain & Copyable`
when both are needed.

`struct Holder<@owned T Any> { var value T }` stores its value by ownership.
Write `Holder<int32>` for plain values and `Holder<@owned string>` for
resources. Both `Holder<@owned int32>` and `Holder<string>` are errors.
Use `Holder<@owned U>` to forward a parameter `U` that may own resources.
The marker disappears for plain specializations. This storage rule covers
fields and `oneof` payloads. Method arguments and results declare transfers
separately. A return of `@borrow(this) T` lends a plain record in place.
Scalar specializations copy. When a generic oneof copies its borrowed
payload, a result such as `Step<int32>` carries no loan from the cursor.

Prefer `identity(x)` when the arguments determine the types. Write
`identity<uint8>(1)` to select a width explicitly. Explicit arguments bind
a prefix. The remaining arguments can still be inferred.

A method may declare its own parameters alongside the receiver's.

```atl
from std.generics import Integer

struct Counter<T Integer> {
	var value T

	@pure
	func plus<U Integer>(step U) T => unchecked(this.value + T.wrap(step))
}
```

For `c Counter<uint16>`, both `c.plus<byte>(1)` and `c.plus(byte(1))`
return `uint16`. Each body is checked using the declared bounds.
Classes can declare generic virtual and abstract methods. The call selects
the type arguments and the receiver selects the implementation.
Generic interface methods require static dispatch. Operators and lifecycle
hooks cannot introduce their own type parameters.

An `@immutable` type argument stays immutable through nested generic types.
Import `Immutable` from `std.generics` to test `if T is Immutable`.

```atl
from std.generics import Any

@requires_mutable(A, C)
class Layout<A Any, B Any, C Any> {
	func measure(@borrow_mut first A, template B, @borrow_mut last C) {}
}
```

`Layout<Widget, @immutable Widget, Widget>` is valid. Freezing `A` or `C`
is a compile error, even through an alias or a forwarded argument. The
same rule applies to structs and generic functions. List each required
type parameter once. Extents and phantom parameters are ineligible.

On an ordinary method the requirement restricts just that method.
`Weak<T>.write` uses `@requires_mutable(T)`, so `Weak<@immutable Scene>`
can read but cannot write, even inside `unsafe`. Unavailable bodies are
skipped. The condition cannot change a virtual slot, operator, error
conversion or lifecycle method. No runtime metadata is needed.

### Structural contracts

```atl
interface Writer {
	func write_all(data byte[]) Result
}

func send_frame<W Writer>(@borrow_mut out W, frame byte[]) Result {
	out.write_all(frame)?
}
```

`<W Writer>` accepts any type with the public methods promised by
`Writer`. Parameter names, defaults, types, ownership and required
effects are part of the contract. The type needn't declare `: Writer`.
The compiler checks the body against those promises, including calls
through helpers. Calling `out.seek()` fails even if every caller passes
a file.

Use `@borrow_mut out W` for a concrete specialization. Matching alone
emits no table. Use `@borrow_mut out Writer` for a borrowed view with
dynamic dispatch. A concrete value can become a view structurally.
Tests and casts between unrelated interface views see only explicitly
declared implementations. Creating a view elsewhere never changes their
result.

For `Reader | Writer`, a call must be valid for every alternative.
Omit an argument only when they agree on its default value.
`Reader & Writer` promises the members of both. If two interfaces agree
on the signature of `read` and only one promises `@pure`, their intersection
allows a pure call. Their union needs both to promise purity.

### Associated types

```atl
from std.generics import UnsignedInteger

interface Source {
	type Item UnsignedInteger

	@pure
	func read() Item
}

struct Packet {
	type Item = uint16

	@pure
	func read() Item => 7
}

@pure
func first<S Source>(source S) S.Item => source.read()
```

`type Item UnsignedInteger` requires a public type alias satisfying
`UnsignedInteger`. Each implementation chooses its own type.
`first(Packet{})` returns `uint16`. Inside the interface, `Self` means the
implementing type. `Integer` declares `func try_add(other Self) Result<Self>`
so both operands and the successful result share the same type. Its static
`parse` method also returns `Result<Self>`, so a function with `T Integer`
can return `T.parse(text)` directly as `Result<T>`.

A static interface method may declare independent type parameters, as in
`static func wrap<N IntegerLike>(value N) Self`. The implementation must
accept every input the interface permits. It may rename `N` or use a
broader constraint. The call `T.wrap(value)` resolves at specialization.

Use `S.Item` wherever the exact type matters. A bound `U S.Item` requires
`U` to be that type, including its immutable qualification. If `S.Item`
is itself an interface, another type implementing it does not have that
identity. A bound such as `C Source & ReaderOf<C.Item>` can use `C.Item`
because `Source` independently guarantees it.

`if S.Item is Reader` selects the branch for that associated type at
specialization. Inside a generic record, `type Input = S.Item` lets you
write the same test as `if Input is Reader`.

On a single method, `@always(U is S.Item)` applies
the same restriction without restricting the enclosing type. With
`@always(S is Source && U is S.Item)`, the promise about `S` is also
available in the parameter and return types. Splitting the clauses across
two `@always` attributes has the same effect. An interface using `Self` or
associated types is a compile-time constraint and cannot be used as a dynamic view.

### Explicit phantom parameters

```atl
from std.attributes import phantom
from std.generics import Any

struct Handle<@phantom T Any> {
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
- Conditions, logical operators, assertions and the test in `?:` require
  `bool`. Compare counts with zero and nullable values with `null`.
  `if index := map.find(key)?` accepts a present index of zero. To read
  a nullable boolean with a fallback use `if enabled ?? false`.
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

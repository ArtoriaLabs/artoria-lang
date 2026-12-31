# Types and memory

- Classes are heap allocated, with one parent class plus interfaces, like C#.
- Structs are inline values: locals use stack/register storage, fields live inside
  their containing object, array elements live inside array storage, and globals
  use static storage. Separate heap allocation is explicit; its spelling is open.
- Storage and ownership are separate: a stack-local struct can own a heap buffer.
  Choosing stack storage does not by itself prohibit allocations inside its methods.
- Memory must be explicitly cleaned up. Reference counting may be offered as an
  opt-in mechanism; it must not be imposed on every object.
- Keep cleanup visible through `scoped`, `pending`, explicit calls or `defer`.
  The analyzer rejects missing destruction, release or join obligations.
- `.new()` and `.destroy()` authorize underlying allocation/deallocation without
  separate low-level calls. Support a replaceable default allocator and per-object
  overrides, including user-written allocators. See allocation rules below.
- Use `usize` for lengths, capacities and indices, and `isize` for signed
  displacements. Their width follows the target address size. Use a fixed
  width such as `uint32` when a file format or protocol specifies it.
- Immutable strings, inspired by Go; one `string` type with ownership/access modes
  for static text, dynamically owned storage, and borrowed views.
- Analyzer-enforced attributes such as `@immutable` and `@data_class`.
- `@readonly` applies to fields, variables, and instance methods. Type qualifiers
  such as `@immutable` apply at one level, not recursively to an object graph.
- `@private_set var len, capacity usize` allows public reads. Only the declaring
  type can initialize, assign or mutably borrow these fields. A `@readonly`
  field stays fixed after construction.
- Generics use `<T Any>` or a more specific bound, leaving `[]` for arrays/indexing. Concrete type arguments specialize functions and records at build time.
  Calls can specify the first type arguments and infer the rest from values.
- A struct, class or oneof can give trailing type parameters defaults.
  For `struct Pair<A Any = int32, B Any = A>`, `Pair` means `Pair<int32, int32>`
  and `Pair<byte>` means `Pair<byte, byte>`. Both spellings use the same
  specialization as their fully explicit forms.
- A plain struct with no storage-bearing fields has size zero and alignment
  one. Its value still has a distinct type. Lists of these values track
  length and capacity without allocating element storage. Classes and
  structs with explicit lifecycle methods retain addressable storage.
  The layout queries in `std.memory.layout` return `usize` at compile time.
  `size_of<T>()` is the inline byte size and `align_of<T>()` the required
  byte alignment. `aligned_offset<T>(start)` rounds up to the first offset
  suitable for `T` from an aligned base. `max_elements<T>()` is the largest
  count whose byte span fits `isize`. A zero-sized element has the same
  logical count limit as a byte.
  A generic `if size_of<T>() == 0` selects its branch at specialization,
  so unused storage operations require no provider.
- Declare methods inside the type they belong to.
- Classes and structs can nest classes and structs. Classes can also contain
  enums. Enums cannot contain classes or structs. Nesting is lexical and adds
  no enclosing object reference. A private nested type is visible only within
  its enclosing type. No partial declarations.

## Numeric representations

`bit_cast<To>(value)` preserves all bits in the target's native byte order.
The result is an independent value. Both types must satisfy `NumericLayout`
from `std.generics` (integers, floats and fixed arrays of either, including
nested arrays). Sizes must match at compile time. Records, booleans, enums,
slices and owners are excluded.

```atl
from std.contracts import requires
from std.generics import NumericLayout
from std.memory.layout import bit_cast, size_of

@requires(size_of<T>() == 16)
@pure
func lanes<T NumericLayout>(value T) uint32[4] {
	return bit_cast<uint32[4]>(value)
}
```

`bit_cast<uint32>(float32(1.0))` gives `0x3f800000`. Numeric conversions
use the value instead. Use explicit byte order for files and protocols.

The `Float` constraint exposes the matching unsigned word as `T.Bits`.
For `float32` it is `uint32`, for `float64` it is `uint64`. Use
`T.from_bits(word)` to recover the float.

```atl
from std.generics import Float

@pure
func bits_of<T Float>(value T) T.Bits {
	return value.bits()
}
```

## Compile-time functions

A `const` initializer can call an ordinary `@pure` function or method
when its receiver, arguments and scalar body can be evaluated at compile
time. The compiler still checks the whole function for every input allowed
by its signature and contracts. The same function can take runtime inputs.

`@comptime @pure` requires a free function to run during compilation.
It has no runtime address. Use it in expressions, array lengths and contracts.
Both forms support integers, floats, booleans, enums, bitflags, static strings,
scalar locals, arithmetic,
bit casts, `if`, integer range loops, conditional and `switch` expressions
and nested calls. Ordinary `@pure` functions can update scalar locals and
parameters. A postcondition still sees the original arguments. Fixed-array
limits apply after specialization.

Import `type_name` from `std.generics` for a compile-time diagnostic string.
`type_name<byte>()` yields `"uint8"`. Aliases resolve to the same type.
Only names used as runtime strings need storage in the executable.

Names can coincide or be abbreviated. For identity, import `type_id` and
`TypeId` from `std.generics`. `type_id<byte>() == type_id<uint8>()` is true.
Two distinct types with identical layouts have different IDs. `TypeId` is
opaque and supports equality only. IDs are local to one build and need no
names or reflection table.

Use `TypeKey<Family>` from `std.generics` to keep operations available
after erasing a type. A family is an ordinary type chosen by the caller.

```atl
from std.generics import Integer, TypeKey
from std.memory.layout import size_of

struct Packets {}
type Width func() usize

@pure
func numeric_width<T Integer>() usize => size_of<T>()

@pure
func width(key TypeKey<Packets>) usize? {
	if read := key.resolve<Width>(numeric_width) {
		return read()
	}
	return null
}
```

`width(TypeKey<Packets>.of<int32>())` yields 4. A string key yields null.
The function must have one type parameter and match the requested signature
for every type in its bound. Only reachable requests and matching types in
the same family supply callbacks. `key.id()` returns the underlying `TypeId`.

```atl
from std.generics import Any
from std.memory.layout import size_of

@comptime @pure
func encoded_size<T Any>(count usize) usize {
	return 4 + count * size_of<T>()
}

struct Packet {
	var data byte[encoded_size<uint16>(8)]
}
```

## Type aliases

`type Name = ExistingType` gives a concrete type another name. Aliases preserve
type identity, methods, ownership rules and generic specializations. Put
ownership and borrowing qualifiers at the use site. Alias cycles are errors.

```atl
type PacketId = uint32
type Inbox = List<@owned string>
```

`byte` and `bytes` are built-in aliases for `uint8` and `List<byte>`. A buffer from `data := bytes.new(256)?` has
the same capacity, cleanup obligation and API as `List<uint8>.new(256)?`.
Use `byte[]` for a borrowed slice.

## Function types

```atl
from std.generics import Plain

type Transform<I Plain, O Plain> func(item I) O

func apply<I Plain, O Plain>(item I, work Transform<I, O>) O => work(item)

@pure
func widen(item int32) int64 => int64(item)
```

`apply(12, widen)` infers both types from the signature. Write
`identity<int32>` to pass a particular specialization of a generic function.
The callback must match the parameter modes, result and caller obligations.
A [stack contract](../compiler/stack.md#limits-and-trust) belongs on a
named callable such as `type Lookup func(i usize) byte`. A transparent
alias cannot add one.

An inline function literal has the same parameter and return syntax, with
no name. For example, `apply(12, @pure func(item int32) int64 => int64(item))`
uses a single expression. A braced body can contain multiple statements.
A function value carries a code address. Pass local state as an explicit
argument instead of capturing it.

## Distinct integers

`type UserId int32` creates a distinct integer with the storage and alignment
of `int32`. Apply `@range` to the declaration to restrict its values. Both
endpoints are inclusive compile-time integers.

```atl
from std.contracts import range

@range(min: 1, max: 10**5)
type UserId int32

@pure
func as_id(n int32) UserId? {
	if n < 1 || n > 10**5 {
		return null
	}
	return UserId(n)
}
```

A literal can initialize a `UserId` directly. Convert other integers explicitly
after proving their bounds. If the range excludes zero, supply a valid initial
value for each variable, field and fixed array element. `type Account = UserId`
keeps the same restrictions. An alias cannot introduce a range.

Arithmetic keeps the distinct type. For `id + 1`, prove `id < 10**5` first.
The literal offset must fit the storage type. Every result must fit the declared
range, including intermediate results inside `checked` and `unchecked`.
An unproven range is a compile error.

## Numeric literals and conversions

- Without an expected type, integer literals infer `int32` and decimal
  floating-point literals infer `float64`. A declaration, parameter, or return
  type supplies the expected type when available; no repeated cast is needed.
- Integer literals must fit their selected type. An explicit wrapping cast
  such as `unchecked(uint8(257))` selects the low eight bits. Never widen or
  truncate an out-of-range literal implicitly.
- Use `Type(value)` for explicit numeric conversion. A widening conversion such
  as `int64(uint8_value)` produces `int64` without an error path; the compiler
  recognizes that every source value is representable.
- ATL converts integer values implicitly only when their proven range fits.
  For example, after `if n < 0 { return }` an `isize` can supply a `usize`.
  Borrowed storage still needs the exact type. Mixed integer operands use
  one of their existing types, preferring the wider type and then signed
  when both operands fit. A shift keeps the left operand's type.
- `IntegerLike` from `std.generics` accepts integers, bounded IDs, enums and
  bitflags. It promises an integer representation. Use `Integer` for arithmetic.
  `Type.wrap(value)` takes an `IntegerLike` and keeps the low bits, so
  `uint8.wrap(300)` yields 44. `Type.try_from(value)` accepts `NumberLike`
  (`IntegerLike | Number`) and returns `Result<Type>`. Both are inline ATL
  methods using `unchecked(Type(value))` and `checked(Type(value))`.
- Ordinary integer arithmetic must be proved safe from overflow/underflow.
  Otherwise require a checked operation returning `Result` or an explicitly named
  wrapping operation. Wrapping must remain visible in source for code review.
- `float32` and `float64` use native IEEE arithmetic. Converting to a float can
  round. `int32.try_from(x)?` truncates a float toward zero before checking the
  integer range. NaN reports `CommonError.InvalidValue`, infinity or a value outside the
  destination reports `CommonError.Overflow`. The same rules apply to all integer widths.
- Import `from std.math.decimal import Decimal` for exact base-10 quantities.
  `Decimal.parse("0.1")?` and `Decimal.parse("1e-1")?` store the same signed
  128-bit coefficient scaled by 10¹⁸. Arithmetic is exact by default.
  Import `Rounding` from the same module to round explicitly.
  `price.quantize(2, Rounding.half_even)?` rounds to cents.
  `price.round_to(step, Rounding.floor)?` rounds down to a multiple of a
  positive step such as 0.05. Pass a mode and `places` (−20 through 18) to
  `try_div`, `try_mul`, `try_sqrt` or `try_ln` to round once.
  `a.try_ln_ratio(b, mode)?` takes the natural log of a ratio of positive
  amounts without rounding the division first. `price.to_fixed(2)?` keeps two
  fractional digits, using half-even by default.
- `DecimalView.parse(text)?` borrows a finite decimal token. It preserves
  every digit for display and numeric comparison, including exponents.
  `view.to_decimal()?` requires an exact fit. Supply a rounding mode and
  optional `places` when a conversion may discard digits.

```plaintext
count := 10                 // int32
ratio := 0.5                // float64
var total int64 = 10
var distance float32 = 0.5

var my_uint8 uint8 = 10
something := int64(my_uint8)
```

## Compile-time contracts

### Field relations

```atl
from std.contracts import always

@always(read <= write && limit >= write)
struct Window {
	var read, write, limit usize

	@pure
	func remaining() usize {
		return this.limit - this.write
	}

	@no_heap
	func push() bool {
		if this.write == this.limit {
			return false
		}
		this.write += 1
		return true
	}
}
```

Use `<=` or `>=` and join clauses with `&&`. Compare a field with another
field of the same integer type or with a constant expression. A bound can
use literals, named constants, constant parameters, `size_of<T>()`, integer
arithmetic and a parenthesized conditional. For example,
`@always(used <= (PAGE_SIZE - 16) / size_of<T>())` requires a nonzero
element size. Overflow and division by zero are compile errors.
In `@always(len <= capacity && capacity <= LIMIT)` the compiler also
knows `len <= LIMIT`.

Defaults, composite literals and each assignment must satisfy every
applicable relation at compile time.
Give the compiler a guard when it cannot prove a write. `unchecked` only
changes arithmetic. It cannot waive the contract. Lending an individual
constrained field for mutation is an error. A whole struct may be lent.

### Functions and methods

Import contracts from `std.contracts`. They add no runtime checks or metadata.

| Contract | What the compiler proves |
| --- | --- |
| `@requires` | The caller establishes the condition at entry. The body may consume it. |
| `@always` | The caller establishes it at entry. Every change must preserve it, including on error paths. |
| `@ensures` | Every successful exit establishes it, including fallthrough. A failing `Result` promises nothing. |

The compiler also uses these facts to bound [recursive calls](../compiler/stack.md#recursion).
The separate `@stack_limit` contract limits peak bytes across calls.

```atl
from std.contracts import always, requires, ensures

@requires(available > 0)
@always(available >= minimum)
@ensures(available == minimum)
@no_heap
func drain(@borrow_mut available usize, @readonly minimum usize) {
	for available > minimum {
		available -= 1
	}
}
```

Compare integer parameters, stored fields such as `this.capacity`, lengths and
constants of the same type. Use `<`, `<=`, `==`, `!=`, `>=` or `>` and join clauses
with `&&`. A write that temporarily breaks `@always` is an error, even if the
next statement restores it. An unprovable mutable alias is also an error.

In `@ensures` a value parameter means its captured input. Borrowed storage
means its contents at exit. A constructor may state `@ensures` on initialized
fields. Both `items := List<int32>.new(n)?` and `items.reserve(n)?` establish
`items.capacity >= n`. Ignoring the error establishes nothing. Writing to
either operand invalidates that fact, even before inspecting the `Result`.
A call that may change a global invalidates proofs about aliases of it.

Inside `@ensures`, `old(x)` means the integer value of a parameter, stored
field or length at entry, after argument evaluation. It costs no storage.
A constructor has no entry value for `this`. The result has no entry value.

```atl
from std.contracts import always, requires, ensures

@always(len <= capacity)
struct Cursor {
	var len, capacity usize

	@requires(items.len <= this.capacity - this.len)
	@ensures(this.len == old(this.len) + items.len && this.capacity == old(this.capacity))
	@no_heap
	func advance(items byte[]) {
		this.len += items.len
	}
}
```

For unsigned integers, `@requires` and `@ensures` can bound a two-term sum
with `<`, `<=` or `==`. The condition above means `this.len + items.len <=
this.capacity`. A guard on the remaining space proves that the addition fits.
Known gaps add along a chain. For example, `a + 3 <= b && b + 5 <= c`
proves `a + 8 <= c`. A nonwrapping sum keeps its bound when terms are
reordered or replaced with smaller values.

In a loop, `low < high` makes `low + (high - low) / 2` strictly less
than `high` for unsigned integers. To use a bound such as `high <= data.len`
across iterations, ATL checks it on entry and on every path back to the
guard, including `continue`. A bound used after the loop must also hold
when the body runs zero times.

Use `return` in `@ensures` for a value or a projection of the result. For example,
`@ensures(return < slots.len)` on a function returning `Result<usize>` lets
the caller write `i := locate(slots, key)?` followed by `slots[i]`. Each
successful exit must prove the bound. A nested field like `this.slots.len`
must be accessible through stored fields. `@ensures(return.len == items.len)`
proves the returned collection has the input length. It can describe either
the length of a slice or an integer field stored in the result. As with other
postconditions, a later write to either side can invalidate the fact.

Wrap a restricted call in a function that proves its entry conditions before
passing it as an unrestricted callback.

```atl
from std.contracts import always
from std.generics import Any, Comparable

struct Operations<T Any> {
	@always(T is Comparable) @pure
	func same(a, b T) bool => a == b
}
```

`T is Bound` strengthens the bound only inside that function or method.
Other methods of the same type remain available. Import `Any` and `Comparable`
from `std.generics`. Prefer aliases for long bounds using `&` and `|`.
For a closed choice such as `A | B`, the `else` branch of `if T is A`
can use the value as `B`. A third possible type would need another test.

## Exponentiation

`**` takes an integer exponent and keeps the base type. It associates to the
right and binds more tightly than a leading sign. `2**3**2` is 512, `-2**2`
is −4 and `(-2)**2` is 4. A zero exponent produces one, including `0**0`.
`^` remains bitwise XOR.

An integer base requires a nonnegative exponent. A known negative exponent
is an error. For dynamic signed exponents, prove the sign or handle
`checked(base ** n)`, which can report `InvalidArgument` or `Overflow`.
Floating-point bases support negative exponents using reciprocal arithmetic
at their own precision, e.g. `2.0**-3` is 0.125. Floating-point exponents
are unsupported.

## Integer arithmetic

For unsigned words, `x.mul_high(y)` returns the high half of the full
product. `x.mul_fold(y)` XORs the two halves. `x.try_mul_mod(y, n)?`
reduces the full product modulo `n` and fails only when `n` is zero.
Generic code can use all three through `UnsignedInteger`.

Import `mul_wide` and `div_wide` from `std.math.bits` for unsigned 64-bit
arithmetic with two-word intermediates. `mul_wide(x, y)` returns `low` and `high`.
`div_wide(high, low, divisor)?` returns `quotient` and `remainder`.
A zero divisor yields `DivisionByZero`, and `high >= divisor` yields `Overflow`
for a nonzero divisor.

- Ordinary operators require a proof that the operation is valid. Track
  constants and small sets of ranges from local conditions. Bound analysis
  cost. Widen or discard facts when wrapping or merging paths becomes complex.
  Invalidate facts on mutation or writable aliasing. Acceptance is independent
  of optimization settings. For a direct call to a pure function returning
  one integer operation, the compiler can infer a range from the captured
  inputs. A virtual override may compute a different result.
- Bitwise operations preserve provable bounds. For example, `x & 7` gives
  0 through 7, `(x & 7) | 8` gives 8 through 15 and `x | 1` cannot be zero.
  An unsigned `value / (x | 1)` needs no division guard.
- `checked` and `unchecked` are global compiler expressions. Integer methods
  such as `wrap_mul` and `try_div` are ordinary inline ATL. Prefer expressions
  for arithmetic, especially when combining operations.
- `checked(expr)` checks each integer operation and produces one
  `Result<T, CommonError>`. Stop at the first overflow, underflow or division
  by zero, even if a later operation could bring the value back into range. Signed
  minimum divided by `-1` overflows. Preserve evaluation order and evaluate
  each operand once. A shift count outside `[0, bit_width)` yields
  `InvalidArgument`. A trailing `?` propagates the failure from the function.
- Inside `checked`, an explicit integer conversion checks representability
  and reports `Overflow` on failure. Each arithmetic operation uses its own
  operand width. A wider final cast cannot repair an earlier overflow.
- Built-in array, slice, list and map reads supply their values directly.
  A bad index yields `Bounds`, a missing key yields `NotFound`. User-defined
  indexing follows the same rules as calls. No inner `?` is needed.
- Calls inside `checked` must be verified `@pure`. A call returning
  `Result<T, CommonError>` supplies its success value directly. On failure
  stop and yield that error from `checked`. Handle other error types outside
  the expression. Only an outer `?` can convert the error via `@from_err`.
  Explicit increments and decrements are allowed. A failed update leaves
  its target unchanged. Earlier completed side effects remain.
- Path composition requires `checked(root / "assets" / "textures")`.
  It returns `Result<@owned Path>`, like `root.join("assets")`.
  An `@operator(div)` method can allocate the joined string. It must be free
  of other external effects. Ordinary calls in its operands still require
  `@pure`. Intermediate paths are released on both success and failure.
  Apply `?` once to propagate, or match the result locally.
- `unchecked(expr)` requests wrapping integer arithmetic with a plain result.
  Addition, subtraction, multiplication, powers and explicit integer casts wrap at
  each operation's width. A postfix update writes the new value and yields
  the old one when used in an expression. Evaluate fallible inputs first.
  Reject calls returning `Result`, even with `?`.
  Other operations require the usual proof of safety. For `/` and `%`,
  exclude zero divisors and signed minimum with `-1`. Reject unproven
  operations at compile time.
- Lower primitive checks without allocation. Elide proven checks and avoid
  materializing intermediate results.

```plaintext
@pure
func area(width, height uint32) Result<uint32> {
    return checked(width * height)
}

func image_size(width, height, channels uint32) Result<uint32> {
    return checked(area(width, height) * channels)
}

value := checked(a / b * c + d * f)?
dot := checked(a[0] * b[0] + a[1] * b[1] + a[2] * b[2])?
size := checked(uint32(width * height * channels))?
checked(all_tries++)?
if counter < 255 {
    counter++ // proven safe for a byte
}
delta := offsets.at(index)?
position = unchecked(position * stride + delta)
old := unchecked(counter++) // for a byte at 255, old is 255 and counter becomes 0
unchecked(counter--)

func add_wide(a, b int32) int64 {
    return int64(a) + int64(b) // every possible sum fits int64
}
```

## Checked casts

Allow compiler-owned type identity/compatibility information for dynamic `is`/`as`.
This limited runtime type information remains in release builds where needed;
it does not expose reflection APIs.

- `value is T` checks compatibility; `value as T` returns a borrowed `T?` view,
  null on mismatch. Preserve readonly/mutable borrowing and source lifetime;
  do not allocate, retain, copy an owning value, or transfer ownership.
- A successful cast guard binds a non-null borrow for the branch. Preserve
  the source borrow mode. A mutable guard requires mutable access to the
  original storage. To take ownership, remove the element explicitly with
  `node := scene.children.remove(0)?` and arrange cleanup on that owner.
- Statically known upcasts require no runtime test. Dynamic checks use immutable
  records per participating type: an opaque identity, parent relationship, and
  supported interface entries. Dispatch references reach these records. Include
  only the metadata needed by reachable operations. Keep class names and
  symbols in debug information. Release dispatch and cast metadata contain
  no class names. No object registry, per-object registration, field enumeration,
  or type-name lookup.
- Exact-type tests can compare identities; ancestor/interface tests may traverse
  the corresponding records. Do not promise constant-time arbitrary casts or zero
  metadata cost. Record layout and cross-module identity/ABI remain open.

Class guards for `List<@owned Node>` propagate an indexing error
with `at(0)?` or skip a missing element with `get(0)`. A type mismatch skips
the cast body in both cases.

```atl
if camera := (scene.children.at(0)?) as Camera2D {
	println(camera.name)
}

if @borrow_mut camera := (scene.children.at_mut(0)?) as Camera2D {
	camera.set_zoom(2.0)
}

if @borrow_mut node := scene.children.get_mut(0) {
	if camera := node as Camera2D {
		camera.set_zoom(2.0)
	}
}
```

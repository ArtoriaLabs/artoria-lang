---
name: artoria-lang
description: Write, inspect, debug and test Artoria (ATL) .atl code and atl.mod projects. Use for ATL APIs, effects, ownership, generics, contracts and compiler errors.
---

## Find the API first
```sh
atl inspect List                         # public members, docs, import and source location
atl inspect -source List.append          # body, ownership and effects
atl inspect sqlite                       # suggests std.database.sqlite3 on a miss
atl inspect std.database.sqlite3.Database.open
atl inspect -std -search sort -limit 5   # case-insensitive fragment
atl inspect -root src Widget             # live project sources
atl inspect -root src/ui.atl -all        # include private declarations
atl inspect -json -exact string.split    # no fallback for automation
atl check main.atl
atl run main.atl -- args
atl build -release -O2 -o app main.atl
atl build -timings main.atl               # compiler phases, slow bodies, pass counts, cache hits
atl run -profile time.tsv main.atl        # native calls and inclusive ns by source declaration
atl run -profile time.tsv -profile-filter world.update main.atl
atl test -jobs 4 tests
```
Match build flags on lookup (`-target linux-amd64`, `-debug`, `-D FEATURE`). `inspect` reads declarations. Use `check` to validate calls.
In `atl.mod` put `module demo`, dependencies like `require ../tools` on separate lines.
`demo.ui` maps to `ui.atl` or `ui/export.atl`. Pick one.
`from demo.ui import Window as Panel` renames a binding. `import demo.ui` gives `ui.Window`. `from demo.ui export Window` forwards it.

## Program and errors
Use tabs, ASCII identifiers and `=> expr` for one-expression functions. Avoid shadowing. Even a static method's parameter must differ from field names.
Start with `func main()` for status 0, or handle failures at an `int32` entry point.
```atl
from std.collections.map import Map

func report(text string) Result {
	scoped counts := Map<string, usize>.new()? // Destroy at block exit. Allocation can fail.
	for word in text.fields() {
		count := counts.entry(word, 0)? // Mutable loan of a slot. Insert zero only for new words.
		count = checked(count + 1)? // Write through the loan. Propagate overflow.
	}
	for word, count in counts { // Key and value. No extra lookup.
		println(f"{word}: {count}"?) // Building a string can fail. println(word, count) streams.
	}
}

func main() int32 {
	switch report("one two two") {
		case .Success:
			return 0
		case .Err(err): // Result defaults to void success and a plain CommonError.
			eprintln(err)
			return 1
	}
}
```
`Result<T>` defaults to `CommonError`. Use `?` to propagate failure. Return a matching `Result` directly. Handle every branch when switching.
`Result<T, Error>` carries an owning error. After reporting one, destroy it or transfer ownership.
`T?` is optional. `if x := opt { ... }` unwraps, `opt ?? value` supplies a default.
Below, each complete block is a separate `*_test.atl` file. Run with `atl test path/to/file_test.atl`.

## Effects, safe arithmetic and bounds
The compiler can require `@pure` (no heap or mutable external state) or `@no_heap` (effects allowed, including cleanup without allocation).
`x := expr` infers the type. `var i usize = 0` fixes it. `**` is power, `^` XOR.
```atl
from std.contracts import requires, range
from std.errors import CommonError

@range(min: 1, max: 10**5)
type UserId int32 // Distinct. Zero is invalid, so initialize explicitly.
type Account = UserId // Transparent alias. Same identity and constraints.

@pure
func identify(n int32) Result<UserId> {
	if n < 1 || n > 100000 {
		return_err CommonError.Bounds
	}
	return UserId(n) // Safe after the guard. Arithmetic on UserId must also stay in range.
}

@requires(i < data.len) @pure
func read(data byte[], i usize) byte => data[i]

@pure
func twice(data byte[], i usize) Result<byte> {
	if i >= data.len {
		return_err CommonError.Bounds
	}
	return checked(read(data, i) * 2) // The index is proven. The product could overflow.
}

@test @pure
func example() Result {
	var id Account = 42
	assert(identify(42)? == id && twice(b"\x06", 0)? == 12)?
}
```
`T[N]` fixed array, `T[]` slice. Use `usize` for lengths and indices.
Contiguous `data[i]`, `data[a..b]` need proof. End is exclusive. Use `for i in usize(0)..data.len` or `for i, value in data`.
For dynamic input use `.get(i)` (optional), `.at(i)?`, `.at_mut(i)?`, `.set(i, value)?` or `.slice(a, b)?`.
`unchecked(expr)` means intentional wrapping. Otherwise prove the range, widen, or propagate `checked(expr)?`.
Fixed-width integers include `int128`, `uint128`, `int256`, `uint256`. Use `T.min_value`, `T.max_value`, `T.parse(text)?` for any `T Integer`. A struct's `const` members are accessed through its type.
`BigInt` grows dynamically. `parse` and `to_string` accept bases 2..36. `div_rem` truncates toward zero. Conversion back to a fixed width can fail.
```atl
from std.math.big import BigInt

// Keep the full product even when it exceeds 256 bits.
func mul_div(a, b, divisor uint256) Result<uint256> {
	scoped x := BigInt.from_int(a)?
	scoped y := BigInt.from_int(b)?
	scoped d := BigInt.from_int(divisor)?
	scoped product := x.mul(y)?
	scoped quotient := product.div(d)?
	return quotient.to_int<uint256>()
}
```
```atl
// From the BitSet approach. Validate both lengths once, then borrow each destination.
@no_heap
func combine(@borrow_mut dst uint64[], src uint64[]) Result {
	for (@borrow_mut word), mask in zip_equal(dst, src)? {
		word |= mask
	}
}

@test @no_heap
func merge_bits() Result {
	var bits uint64[2]
	masks := uint64[2]{1, 2}
	combine(bits[..], masks[..])?
	assert(bits[1] == 2)?
}
```
`zip_shortest` stops at the shorter input. Group one borrowed binding as above or both as `@borrow_mut (a, b)`.

## Owners, loans and UTF-8
```atl
func labels(input string) Result<@owned List<@owned string>> {
	pending out := List<@owned string>.new()? // Clean up if a later allocation fails.
	for part in input.split(",") {
		out.append(part.clone()?)? // Copy the text. A split part only borrows input.
	}
	return move(out) // Success transfers cleanup to the caller.
}

@test
func store_labels() Result {
	scoped names := labels("one,two")? // Runs destroy() at this block's exit.
	if first := names.get(0) {
		println(first)
	}
	assert(names.at(1)? == "two")?
}
```
`move(x)` consumes x. `pending` cleans up on error. Transfer or destroy on success. `scoped` cleans up on every exit.
`destroy()` must be `@no_heap`. Call fallible `finish()?` or `close()?` explicitly.
`defer call()` captures now, runs in reverse order at block exit. `@on_error defer` runs only on failure.
```atl
@pure
func suffix(input string) @borrow(input) string? => input.cut_prefix("id=") // Loan tied to input.

@test
func consume_buffer() Result {
	buf := bytes.copy_of(b"id=42")?
	scoped text := move(buf).take_string()? // Consumes buf even when UTF-8 validation fails.
	assert((suffix(text) ?? "") == "42")?
}
```
`@borrow` reads, `@borrow_mut` grants exclusive access. Keep the source alive and stable.
`string` holds UTF-8. `text.view()` reads bytes. `string.from_utf8(data)?` checks a borrowed slice. `b"\xff"` is binary.
```atl
from std.text import StringBuilder, AsciiString
from std.collections import ViewList
from std.text.parts import StringArray

@depends(input) // Own the index, keep the input borrowed. O(1) lookups.
func fields_of(input string) Result<@owned StringArray> => input.split(",").to_array()

@test
func columns() Result {
	scoped line := StringBuilder.new()?
	line.write("id,海")?
	scoped index := ViewList<string>.new()?
	scoped saved := line.text().split(",").clone()? // Independent strings survive edits to line.
	{
		parts := line.text().split(",") // Lazy. Lookup scans up to the requested field.
		assert((parts[1] ?? "") == "海" && parts[2] == null)?
		key := AsciiString.parse(parts.at(0)?)? // Explicitly validate just the key.
		assert(key.len == 2)?
		for offset, rune in line.text() {
			println(offset, rune.width) // Byte offsets 0, 1, 2, 3. Last scalar takes three bytes.
		}
		scoped by_number := fields_of(line.text())?
		assert(by_number.at(1)? == "海")?
		index.append(parts.at(1)?)? // @retains(this, value) keeps line borrowed.
	}
	index.clear() // @releases(this) ends retained loans, keeps capacity.
	line.clear()
	assert(saved.at(1)? == "海")?
}
```

## How the compiler uses List's contracts
Selected declarations from `std.collections.lists.dynamic`, bodies omitted. `List`, `bytes`, `string`, `Result` and `Error` are global.
```atl
from std.contracts import always, requires, ensures
from std.generics import Any, Plain, Copyable
from std.memory.layout import max_elements

@private type BulkElement = Plain & Copyable // In the SDK this alias lives in internal.memory.slots.

@always(len <= capacity && capacity <= max_elements<T>()) // Must hold through every mutation.
struct List<@owned T Any> { // List<int32> or List<@owned string>. Plain values need no owner marker.
	@private_set var len, capacity usize // Callers can read both.

	@ensures(this.capacity == initial_capacity && this.len == 0) // Known after success.
	func new(initial_capacity usize = 0) { ... }

	@always(T is BulkElement) // Just this method requires Plain & Copyable.
	@requires(items.len <= this.capacity - this.len) // Caller proves once at entry.
	@ensures(this.len == old(this.len) + items.len && this.capacity == old(this.capacity))
	@inline // Ask the compiler to inline a frequently used operation.
	@no_heap // The compiler verifies the allocation promise.
	func extend_reserved(items T[]) { ... }

	@ensures(this.len == old(this.len) + 1) // old captures the entry value inside @ensures.
	@retains(this, value) // Any loans in the stored value must stay valid.
	func append(value @owned T) Result { ... }
}
```
```atl
@test
func make_frame() Result {
	scoped frame := bytes.new(5)? // bytes = List<uint8>. len == 0, capacity == 5.
	frame.extend_reserved(b"ATL") // No allocation. Now len == 3.
	frame.push(1)
	frame.push(2) // len == capacity. Another push here fails to compile.
	frame.append(3)? // May grow. Propagate allocation failure.
	assert(frame[5] == 3)? // append's postcondition proves the index.
}

struct Row {
	var id, quantity int64
}

@pure
func row_view(rows Row[], index usize) Result<@borrow(rows) Row> =>
	rows.at(index) // Forward the Result. The caller keeps the slice alive.

@pure
func row_copy(rows Row[], index usize) Result<Row> =>
	rows.at(index)? // Propagate Bounds, copy a successful row into a new Result.

@test @pure
func edit_rows() Result {
	var rows Row[2]
	rows[0].quantity = 3
	before := row_copy(rows, 0)?
	rows[0].quantity = 7 // The copy is independent.
	@borrow current := row_view(rows, 0)?
	assert(before.quantity == 3 && current.quantity == 7)?
}
```
On a function `@always` must hold at entry and throughout. `@ensures(return < items.len)` can prove a successful result is an index.
Contracts require static proof. Use guards before mutation or access. An unproved condition is a compile error.

## Choosing generic bounds
Every type parameter needs a bound, even on a `oneof`. Import bounds from `std.generics`.
Use `&` when the body needs all the capabilities. Use `|` when any alternative is welcome. Give long constraints a local name.
```atl
from std.generics import Copyable, Plain, Default, Comparable, smallest_typeof
from std.contracts import always
from std.errors import CommonError

// Like FixedList. T[N] needs a default value,
// appending copies one element, and the slots hold no owning resources.
@private type Slot = Plain & Copyable & Default

@always(used <= CAP)
struct Batch<T Slot, const CAP usize> {
	type Count = smallest_typeof(CAP) // Holds 0..CAP inclusive. 255 fits uint8, 256 needs uint16.
	@private var items T[CAP]
	@private var used Count

	@operator(len) @pure
	func len() usize => usize(this.used)

	@operator(view) @pure
	func view() @borrow(this) T[] => this.items[..this.used] // Expose initialized slots only.

	@no_heap
	func add(value T) Result {
		if this.used >= CAP {
			return_err CommonError.CapacityExceeded
		}
		this.items[this.used] = value // The guard proves this index and the increment.
		this.used++
	}

	@always(T is Comparable) @pure // Only this operation needs equality.
	func has(target T) bool {
		for item in this.view() {
			if item == target {
				return true
			}
		}
		return false
	}
}

@test @no_heap
func packets() Result {
	var queue Batch<uint32, 8>
	queue.add(42)?
	assert(queue.has(42) && queue.len == 1)?
}
```
```atl
from std.generics import (
	Any, Integer, IntegerLike, Float, Ordered, type_id, type_name, name_of
)
from std.memory.layout import size_of
from std.math.classify import is_nan

// T.parse returns Result<Self>. The bound gives the body that promise.
@pure
func parse_id<T Integer>(text string) Result<T> => T.parse(text)

@pure
func bits_of<T Float>(x T) T.Bits => x.bits() // Associated type, uint32 or uint64.

// A union accepts either family. IntegerLike includes enums, flags and bounded IDs.
// It promises integer conversion. Use Integer for integer arithmetic.
type WireNumber = IntegerLike | Float

@pure
func as_byte<T WireNumber>(value T) Result<byte> => byte.try_from(value)

// From std.collections.order. Only floating specializations check NaNs.
@pure
func ascending<T Ordered>(@borrow left, right T) bool {
	if T is Float {
		return left < right || (is_nan(right) && !is_nan(left))
	}
	return left < right
}

@comptime @pure
func stride<T Any>() usize => size_of<T>() // Any alone promises no arithmetic.

@test @pure
func widths() Result {
	id := parse_id<uint16>("512")?
	assert(stride<uint16>() == 2 && as_byte(42)? == 42 && ascending(id, uint16(513)))?
	word := bits_of(float32(1)) // Inferred T. No reflection table.
	assert(type_id<uint32>() != type_id<uint64>() && word == 0x3f800000)?
	assert(name_of(word) == "word" && type_name<uint16>() == "uint16")?
}
```
```atl
from std.collections.order import sort_by, lower_bound
from std.math import magnitude

// magnitude<T SignedInteger>(value T) T.Unsigned represents even int16.min_value as uint16.
@pure
func nearer(@borrow left, right int16) bool => magnitude(left) < magnitude(right)

@test @no_heap
func order_by_distance() Result {
	offsets := int16[3]{-32768, 4, -2}
	sort_by(offsets[..], nearer) // Matches @pure type Before<T Any> func(@borrow left, right T) bool.
	assert(offsets[0] == -2 && offsets[2] == -32768)?
	times := usize[3]{10, 20, 40}
	assert(lower_bound(times, usize(21)) == 2)? // Default ordering, requires T Ordered.
}
```
`UnsignedInteger` adds wide-product operations. `Number` covers arithmetic, `Hashable` standard map keys.
`Owned` and `Plain` distinguish cleanup. `Copyable` separately permits copies. `BorrowDescriptor` describes views stored by `ViewList<@borrow T BorrowDescriptor>`.
`SelfContained` excludes retained loans, `Transferable` allows moving to a worker, `Shareable` allows shared reads.
`@comptime` requires compile-time evaluation. `name_of` checks a declaration without evaluating it. `type_name<T>()` describes the resolved type. `type_id<T>()` is equality-only within one build.

## Structural interfaces and printing
```atl
from std.io import Writer

// Writer requires func write_bytes(chunk byte[]) Result.
// No ": Writer" is needed when the public signature already matches.
func send<W Writer>(@borrow_mut out W, frame byte[]) Result =>
	out.write_bytes(frame) // Specialize for W. A call to out.seek() would fail here.

func relay(@borrow_mut out Writer, frame byte[]) Result =>
	out.write_bytes(frame) // Borrow a dynamic interface view when the sink varies at runtime.

@test
func packet() Result {
	scoped data := bytes.new()?
	send(data, b"ATL")?
	relay(data, b"\x00\xff")?
	assert(data.view() == b"ATL\x00\xff")?
}
```
Match public parameter names, types, defaults, modes, effects and returns. A bound can declare `type Bits UnsignedInteger` and use `Self` or `T.Bits`. Such a contract is compile-time only.
```atl
from std.text.format import IRepr, ReprWriter, Printable, DisplayValue
from std.text import StringBuilder

// Like std.time.Duration, write directly into the caller's destination.
struct Span: IRepr {
	var start, end usize

	@readonly
	func repr(@borrow_mut out ReprWriter) Result =>
		out.write("[", this.start, "..", this.end, ")") // @each sends mixed types in order.
}

// std.text.format uses type Printable = DisplayValue | DisplayValue?
func log<T Printable>(@borrow value T) {
	if T is DisplayValue? { // Specialization can unwrap only this branch.
		if item := value {
			println(item)
		}
	} else {
		println(value)
	}
}

@test
func format_span() Result {
	span := Span{start: 2, end: 5}
	log(span) // [2..5) through println and repr
	var missing Span?
	log(missing) // No output
	scoped message := f"range {span}"?
	scoped buffer := StringBuilder.new()?
	buffer.write("range ", span)?
	assert(buffer.text() == message && message == "range [2..5)")?
}
```
`@readonly` protects the receiver. `@each` stops at the first error and skips later arguments. Use `@vararg items T[]` for a homogeneous slice.

## Classes, overrides and ordered traversal
```atl
// A renderer only needs the interface. Each class can inherit one class and implement interfaces.
interface Measured {
	@readonly
	func width(limit usize = 80) usize
}

@abstract
class Widget: Measured {
	@protected @readonly var minimum usize

	@protected @no_heap
	func new(initial_width usize) {
		this.minimum = initial_width
	}

	@abstract @readonly // Every concrete descendant needs an implementation.
	func width(limit usize = 80) usize

	@virtual @readonly // A call selects one implementation.
	func visible() bool => this.minimum != 0

	@traversal @readonly // All participating layers get the event.
	func notify(event string) {
		println("widget", event)
	}
}

@sealed // No further subclasses.
class Button: Widget {
	@private var label @owned string

	func new(text string, pixels usize): base.new(pixels)? {
		this.label = text.clone()?
	}

	@no_heap
	func destroy() {
		defer base.destroy() // Parent cleanup runs last, exactly once.
		this.label.destroy()
	}

	@override @readonly // Keep parameter names, defaults, modes, effects and result.
	func width(limit usize = 80) usize => this.minimum < limit ? this.minimum : limit

	@override @readonly
	func visible() bool => base.visible() && this.label != "hidden"

	@extend_traversal @readonly
	func notify(event string) {
		println(this.label, event) // No base.notify() here. Traversal already calls it.
	}
}

@pure
func fits(view Measured, available usize) bool => view.width() <= available

@test
func menu() Result {
	scoped button := Button.new("Save", 64)?
	assert(button.visible() && fits(button, 72))?
	button.notify("enter")         // widget enter, Save enter
	button.notify.reverse("exit")  // Save exit, widget exit
}
```
`@protected` allows descendant access. `@private` belongs to the type, `@internal` to the file, `@internal(module)` to the module.
Ordinary methods dispatch directly. Override only virtual or abstract methods. Preserve visibility, generic bounds and borrow sources too. No hiding, overloading or `@inline` on overrides.
An explicit derived constructor starts with `: base.new(...)?`. Plain subclasses can inherit lifecycle behavior. Adding owned resources needs both methods.
Traversal visits participating layers even if an intermediate class skips the method. Each body returns void and finishes its defers before the next.

## Iteration, flags and typed failures
```atl
from std.iter import Step, Iterator, Iterable

// A protocol cursor owns its position. Returning End differs from yielding an empty item.
struct Countdown {
	var left usize

	@no_heap
	func next() Step<usize> {
		if this.left == 0 {
			return Step<usize>.End
		}
		this.left--
		return Step<usize>.Item(this.left)
	}
}

@iter_cursor(cursor)
struct Retries {
	var count usize

	@pure
	func cursor() Countdown => Countdown{left: this.count}
}

func display<S Iterable<usize>>(@borrow source S) {
	for value in source { // Fresh cursor for each pass.
		println(value)
	}
}

func drain<I Iterator<usize>>(@borrow_mut it I) {
	for it.next() is .Item(n) { // Consume an existing position. End stops the loop.
		println(n)
	}
}

@test
func retry() Result {
	policy := Retries{count: 3}
	display(policy)
	it := policy.cursor()
	drain(it)
	assert(it.left == 0)?
}
```
Use `KeyValueIterable<K, V>` for map pairs. `@iter_index(offset)` on a cursor supplies the leading index in `for i, item in source`, e.g. a byte offset.
```atl
from std.generics import BitFlags

bitflags Access: byte {
	none = 0
	read, write
}

@pure
func allows<T BitFlags>(granted, required T) bool => granted.has(required)

@test @pure
func masks() Result {
	all := Access.read | Access.write
	assert(allows(all, Access.read) && all.without(Access.write) == Access.read)?
}
```
```atl
from std.concurrent import gather

oneof Rejected {
	Empty
	TooLarge(usize)
}

@pure // Safe to call from a worker. No shared mutable state.
func check_packet(size usize) Result<usize, Rejected> {
	if size == 0 {
		return_err Rejected.Empty
	}
	if size > 4096 {
		return_err Rejected.TooLarge(size)
	}
	return size
}

@test
func validate_batch() Result {
	sizes := usize[3]{80, 0, 5000}
	// ? handles scheduling errors. Each item keeps its own typed result, in input order.
	scoped jobs := gather(sizes, check_packet, workers: 2)?
	for jobs.remaining > 0 {
		switch jobs.next() {
			case .Success(n):
				println("accepted", n)
			case .Err(reason):
				switch reason { // Exhaustive. A new case needs a decision here.
					case .Empty:
						println("empty")
					case .TooLarge(n):
						println("oversize", n)
				}
		}
	}
}
```
`gather_with` also borrows shared context. `@thread_safe` callbacks must use thread-safe operations. Handle each job's result.

## Metadata and persistence
```atl
from std.database.sqlite3 import Database, Value
import std.encoding.json

@json.json_serializable // Only annotated fields participate. No runtime type discovery.
struct Record {
	@json.json_field var id int64
}

@test
func persist() Result {
	scoped db := Database.memory()? // Or Database.open(Path("events.db"))? from std.fs.path.
	row := json.decode<Record>(`{"id":7}`)?
	db.execute("CREATE TABLE events(id INTEGER)")?
	db.execute("INSERT INTO events VALUES (?)", Value.Integer(row.id))? // Bind values separately.
	scoped rows := db.query("SELECT id FROM events")?
	assert((rows.at(0)?).integer(0)? == 7)?
	db.close()? // Report close errors before scoped cleanup.
}
```
```atl
import std.attributes as meta

// Put layout on fields. Adding a cached value must not change the wire format.
@meta.attribute(usage: meta.AttributeUsage.field, kinds: meta.FieldKinds.u32)
struct word {
	@meta.range(min: 0, max: 1) @meta.unique
	var index int64
}

struct Point {
	@word(index: 1) var y uint32
	@word(index: 0) var x uint32
	var cache uint32
}

@no_heap
func pack(view meta.RecordView<word>) Result<uint64> {
	var bits uint64
	for field in view.fields() { // Only x and y, regardless of declaration order.
		shift := field.attribute.index == 0 ? uint64(0) : uint64(32)
		bits |= field.value().as_uint64()? << shift
	}
	return bits
}

@test @no_heap
func position() Result {
	p := Point{x: 7, y: 2, cache: 99}
	assert(meta.read<word>(p, pack)? == 0x200000007)?
}
```

## Inline callbacks and HTTP
```atl
from std.net.http.server import App, Context

@test
func health() Result {
	scoped app := App.new()?
	// Noncapturing callback. Use a struct with handle(ctx) and a Router for shared state.
	app.get("/status", func(@borrow_mut ctx Context) Result => ctx.text("ok"))?
	// In a project, import the module and use app.register<handlers>()? for @route functions.
	scoped ctx := Context.new()?
	ctx.begin("GET", "/status")? // Same handler path, no socket.
	app.handle(ctx)?
	assert(ctx.response.status == 200 && ctx.response.body.equal("ok"))?
}
```

## SDK shortcuts
`std.text` StringBuilder, AsciiString, AsciiChar, FixedString. `std.iter` Step, Iterator, Iterable.
`std.collections.map` Map. `std.collections.order` sort, stable_sort, argsort, lower_bound, select_nth. Also bitset, queue, soa.
`std.math.decimal` Decimal.parse, rounding. `std.math.statistics` quantiles and compensated sums.
`std.fs.path` Path.read_text, write_atomic. `std.os.process` Command. `std.cli` Parser.
`std.net.http` Client. `std.net.http.server` App, Router, Context. `std.net.websocket`, TLS, proxies.
`std.compress` gzip, zlib, zstd. `std.archive.zip` ZIP and ZIP64.
`std.encoding` json, binary, protobuf, base64, hex. `std.database.sqlite3` native ATL, parameterized SQL, transactions, WAL.

## Stack safety and compiler tests
Heap allocation can return an error. Native stack bounds must be proved at compile time. Use `atl stack-report path` to inspect the critical path.
Bound a decreasing argument on every recursive cycle. `@stack_limit` adds a byte ceiling to the proof. An external declaration's bound is trusted.
```atl
from std.generics import name_of
from std.testing.compiler import Fixture, Inspect, Optimization, Profile, build

@test @no_heap
@build(inputs: "", profiles: Profile.all, optimization: Optimization.O2, inspect: Inspect.stack)
func bounded(@borrow_mut fixture Fixture) Result {
	proof := fixture.stack(name_of(nested))? // Renaming the subject without fixing this fails compilation.
	assert(proof.bounded && proof.recursive)?
}

#fixture
from std.contracts import requires, stack_limit

// Match up to 24 parenthesis pairs. Each recursive call spends one unit.
@requires(budget <= 24) @stack_limit(16384) @pure
func nested(text string, budget usize) bool {
	if text == "x" {
		return true
	}
	if budget != 0 {
		if rest := text.cut_prefix("(") {
			if inner := rest.cut_suffix(")") {
				return nested(inner, budget - 1)
			}
		}
	}
	return false
}

@pure
func main() int32 => nested("((x))", 24) ? 0 : 1
```
`#fixture` separates controller and subject. `inputs: ""` declares a self-contained test. List external input paths separated by `\n` or omit `inputs` to rerun every time.
Use `Inspect.ssa`, `Inspect.assembly` or `Inspect.dependencies` for other reports. `-force` bypasses test successes. `-verify-ir` checks compiler IR.
```atl
from std.testing.compiler import DiagnosticPair

@test
const guard = DiagnosticPair{}

#fixture
@pure
func read(data byte[], i usize) byte {
#ifdef ACCEPT
	if i >= data.len {
		return 0
	}
#endif
	return data[i] #expect-error E3008 "i"
}
```
`DiagnosticPair` also compiles with `ACCEPT` defined. Place `#expect-error` and `#expect-note` on diagnostic lines. Comments carry no instructions.
```atl
from std.testing.compiler import Fixture, Project, build

@test @build // Reads PATH. Omit inputs so an old pass never hides a changed tool.
func interoperability(@borrow_mut fixture Fixture) Result<void, Error> {
	scoped project := Project.temporary()? // Runner removes the private directory after the controller exits.
	if !project.set_executable("go")? { // Looks on PATH or accepts a file path.
		fixture.skip("Go unavailable")
		return // Skip records a reason. It does not change control flow.
	}
	project.write("peer.go", "package main\nimport \"fmt\"\nfunc main() { fmt.Print(6 * 7) }\n")?
	scoped result := project.cli("run", "peer.go")? // Runs in the temporary directory.
	result.require_exit()? // An installed tool failing is a failure.
	assert(int32.parse(result.stdout)? == 42)?
	project.reset_executable() // command() and cli() use ATL again.
}
```
For persistent peers, `scoped cmd := project.command(...)?`, `scoped peer := project.start(cmd)?`, `peer.wait_for(marker)?`, run the client, `peer.finish()?`.
In ordinary tests take `@borrow_mut t testing.T` and use `t.skip(reason)` followed by `return`. Skips are never cached. A failure still wins.

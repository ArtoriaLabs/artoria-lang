# Collections and text

`byte` and `bytes` are built-in aliases of `uint8` and `List<uint8>`.
`bytes.new(capacity)?` creates an owning growable buffer with ordinary list
cleanup. Use `byte[]` for a slice or `byte[N]` for a fixed array. Aliases
share type identity, layout, specializations and optimized byte operations.
Use `from std.encoding.endian import append_le` and `append_le(out, value)?`
to append a numeric value. `write_le(offset, value)` and `read_le<T>(offset)`
use little-endian order for each number, including in a fixed array.
An incomplete span returns a bounds error and leaves storage unchanged.
`get_le<T>(offset)` returns `null` on a short read. Offsets count bytes
and may be unaligned.

## Arrays, slices, and lists

Lengths, capacities and iteration indices have type `usize`. A contiguous
allocation must fit the target's signed address range. A list always has
`len <= capacity`, so `items.capacity - items.len` is safe. For a byte
buffer, `items.len + 2` also fits `usize` because `items.len <= isize.max`.
This does not prove the sum fits `isize` or that two more bytes will fit
the current allocation.

- `T[N]` and `T[]` are the short spellings of `FixedArray<T, N>` and `Slice<T>`
  from `std.collections`.
- `T[N]` is a fixed-length array with inline element slots, following struct storage
  placement. Its length cannot change.
- `T[]` is a borrowed view of existing contiguous elements, represented by a storage
  reference and length. Creating a view does not allocate/copy elements, transfer
  their ownership, or authorize resizing. A readonly `T[]` parameter accepts a
  matching array or list. A readonly `byte[]` also accepts text. Mutable slice
  arguments still require an explicit writable view.
- Read suffixes left to right. `T?[]` holds nullable elements, `T[]?` is a nullable
  view and `T?[]?` permits both. An empty view can still be present.
- A struct can supply contiguous access with
  `@operator(view) func view() @borrow(this) T[]` and
  `@operator(view_mut) func view_mut() @borrow_mut(this) T[]`.
  The first method must be readonly. Indexing, iteration and readonly slice
  arguments use the returned view. Writes require the mutable operator.
- `List<T>.new(n)?` starts empty with capacity `n`. Clearing and truncating
  keep that capacity. `items.append(x)?` grows the list as needed.
  Use `items.push(x)` when the compiler can prove `items.len < items.capacity`.
  Otherwise `items.append_reserved(x)?` reports `CommonError.CapacityExceeded`
  when full. Both reserved operations work in `@no_heap` code.
- `items.extend(source)?` appends a view of plain, copyable elements.
  Use `items.extend_reserved(source)` when the compiler can prove that
  `source.len <= items.capacity - items.len`. It cannot grow or fail.
  `items.insert_slice(i, source)?` inserts before `i` and shifts the suffix once.
  All three require a disjoint source. Insertion accepts `i == items.len` and
  reports `Bounds` for a larger index.
- `items.extend_from_within(start, count)` appends a copy of an initialized
  range in the same list. The elements must be plain and copyable. Prove
  `start + count <= items.len` and `count <= items.capacity - items.len`
  before the call. It never reallocates.
- `items.resize(length)?` and `items.take(i)?` require plain elements with
  a default or owned strings. Growing initializes every new slot, including
  previously truncated slots. Shrinking drops removed owners. Taking an
  element replaces it with its default and keeps the length unchanged.
- Reads and writes through `items[i]` require proof of `0 <= i < items.len`.
  Use `items[i].x = value` to update a field or `@borrow_mut item := items[i]`
  to work directly on an element. For a copyable record, `row := items.at(i)?`
  takes a snapshot. `@borrow row := items.at(i)?` borrows the element.
  In a function returning `Result<Row>`, `return items.at(i)?` propagates
  a lookup error and copies a successful row. A function returning
  `Result<@borrow(items) Row>` can forward `return items.at(i)` directly.
- `items[a..b]` borrows a half-open range and requires `0 <= a <= b <= items.len`.
  Missing endpoints default to zero and the length. `items[..]` borrows the
  whole view. Each endpoint is evaluated once, left to right.
- `@borrow block := data[start..+4]` borrows four consecutive elements as
  a fixed array. The count must be a positive compile-time integer. Prove
  `start <= data.len` and `data.len - start >= 4` first.
  The same guard proves `data[start + 3]`. A saved difference such as
  `remaining := data.len - start` also works while its inputs and result
  are unchanged.
  With `@borrow var block byte[4] = data[start..end]` the range must have
  exactly four bytes. Both forms support `@borrow_mut` on writable storage.
- Brackets on contiguous storage never accept `?` or emit a runtime bounds check.
  For dynamic input, use `items.at(i)?`, `items.at_mut(i)?`,
  `items.set(i, value)?` or `items.slice(a, b)?`. For optional access,
  `get(i)` and `get_mut(i)` let a guard skip a missing element.
  These are library methods. Custom types choose their own API.
- A collection can lend its own storage through a method such as
  `func edit(key int64) @borrow_mut(this) T?`. A guard like
  `if @borrow_mut item := table.edit(key)` keeps the declared source
  exclusively borrowed through the last use of `item`. A readonly
  `@borrow(this) T?` allows shared access. The method name is arbitrary.
  With nullable elements, a missing key skips the branch and a present
  null element enters it. Bind an ordinary by-value return before borrowing it.
- Reject destroying or relocating backing storage while a view can still be used.
  This includes moving an inline array and list operations such as `reserve` that
  can relocate storage. The restriction ends after the view's final use.
- A list holds plain values (`List<int32>`) or owners (`List<@owned string>`).
  It destroys owned elements before releasing storage. Use a slice to borrow
  existing elements. `bytes` is an alias for `List<byte>`.
- `ViewList<string>` or `ViewList<byte[]>` from `std.collections` stores
  readonly views. The list owns the index. Each source stays borrowed through
  growth and moves until `clear()` or destruction. `view()` exposes a slice.
- `.insert(i, x)` accepts indices through `.len`. Both insertion and replacement
  (`.set(i, x)`) consume owned inputs even on failure. `.remove(i)` shifts later
  elements left. `.swap_remove(i)` fills the gap with the last element in constant
  time. Both return the removed element, including its ownership.

## Ordering

```atl
from std.collections.order import sort, argsort, permute, lower_bound

sort(values[..])
first := lower_bound(values[..], needle)
scoped rows := argsort(times.view())?
permute(times.view_mut(), rows.view())?
permute(prices.view_mut(), rows.view())?
```

`sort` uses no heap and falls back to heap sort to bound worst-case work.
`stable_sort(data)?` preserves ties. `argsort(data)?` returns stable
destination-to-source indices. `permute` checks length, bounds and
uniqueness before moving any elements. For sorted inputs, `lower_bound`
and `upper_bound` give the start and exclusive end of an equal range.
`select_nth(data, i)` places the item of rank `i` in its sorted position
in linear time. Prove `i < data.len` before calling. Either side may
remain unordered. Use `select_nth_by` to supply the comparator.

Use `_by` with a pure strict ordering on two borrowed elements for custom
orders. For example, `sort_by(data, descending<int32>)`. Both built-in
orders put NaNs last and treat signed zeros as equal.

| Explicit algorithm | Suitable input | Extra space |
| --- | --- | --- |
| `heap_sort` | Bounded stack and no allocation | Constant |
| `insertion_sort` | Short or nearly ordered runs | Constant |
| `binary_insertion_sort` | Short runs with expensive comparisons | Constant |
| `radix_sort` | Integer keys | One key buffer and 256 counters |

Both insertion sorts are stable and can move quadratically many items.
Binary insertion uses at most O(n log n) comparisons. `radix_sort_by` and
`radix_argsort_by` take a pure integer key function and cache each key once.

## Structs of arrays

Use column storage when a loop touches a few fields of many rows. Keep an
ordinary `T[]` when you mostly fetch complete rows at scattered positions.
The choice belongs to the collection. The row type keeps its usual layout.

```atl
from std.collections.soa import SoAArray, SoASlice, SoAList

struct Particle {
	var x, speed, life float32
}

@no_heap
func advance(@borrow_mut rows SoASlice<Particle>, dt float32) {
	for @borrow_mut p in rows {
		p.x += p.speed * dt
	}
}

func simulate() Result {
	var fixed SoAArray<Particle, 64>
	fixed[0] = Particle{speed: 2.0}
	advance(fixed[..], 0.5)
	scoped live := SoAList<Particle>.copy_of(fixed)?
	advance(live.view_mut(), 0.5)
	@borrow_mut lives := live.columns.life
	for @borrow_mut life in lives {
		life -= 1.0
	}
}
```

- `SoARow` from `std.collections.soa` accepts plain, copyable structs with
  defaults and independent fields. A row cannot retain borrows, own resources
  or impose a cross-field `@always`. Each top-level field has a contiguous
  column. Nested structs and fixed arrays stay intact. `column_bytes<T>()`
  gives the storage per row, excluding padding between columns.
- `SoAArray<T, N>` holds `N` rows inline. `SoASlice<T>` borrows a range
  such as `rows[1..]` without repacking. `rows.columns.x` lends an ordinary
  slice of that range. Separate columns can be borrowed independently.
  A live column loan prevents replacing or growing the whole collection.
- `rows[i].x` accesses one field. `p := rows[i]` gathers a copy and
  `rows[i] = p` writes all fields. A local `@borrow_mut p := rows[i]`
  captures the index once. There is no single address for that row.
  To pass it to a function expecting `@borrow_mut Particle`, edit a copy
  and write it back, or pass a column or field directly.
- Brackets require the usual bounds proofs. Use `.get(i)`, `.at(i)?`,
  `.set(i, value)?`, `.slice(a, b)?` or `.slice_mut(a, b)?` for dynamic input.
- `SoAList<T>` shares one length, capacity and allocation across all columns.
  `reserve` copies the live prefix of each column before releasing the old
  block. `push` requires proven spare capacity. `append_reserved` can fail
  and `append` can grow. `swap_remove` fills a hole with the last row.
  Use `from_rows` and `to_list` to convert layouts, or `copy_from_rows`
  and `copy_to_rows` on equal-length views to reuse existing storage.

## Sets of integer IDs

`BitSet` from `std.collections.bitset` stores one bit per possible ID,
rounded up to whole `usize` words. It works best for a bounded domain.

```atl
from std.collections.bitset import BitSet

func visit() Result {
	scoped active := BitSet.new(128)?
	if active.insert(42)? {
		println("first visit")
	}
	for id in active {
		println(id)
	}
}
```

- `insert` and `remove` report whether membership changed or return
  `Bounds` for IDs outside `0..limit`. `contains` returns false outside it.
- Iteration visits set IDs in ascending order, taking time proportional
  to the word count plus the number of set bits. `count()` scans the words.
- `resize(n)` keeps the common prefix and clears newly exposed IDs.
  `reset(n)` reuses storage for an empty set. `clear`, `fill` and `complement`
  keep the current limit. `clone()` makes an independent copy.
- `union_with`, `intersect_with`, `subtract` and `symmetric_difference_with`
  update the receiver and require equal limits, returning `LengthMismatch`
  on a mismatch.

## Iteration

- `for element in collection` iterates fixed arrays, slices, and lists;
  `for index, element in collection` also supplies the index. Evaluate the
  collection expression once. Support ordinary `break` and `continue`.
- `for a, b in zip_shortest(left, right)` stops when either input ends.
- `for a, b in zip_equal(left, right)?` propagates `CommonError.LengthMismatch` before the first iteration if the lengths differ. For sparse views this counts occupied slots, so checking can require an extra pass over the masks.
  Both inputs are evaluated once. A mutable binding requires disjoint inputs.
- In a pair, group attributes explicitly. `for @borrow_mut (a, b) in zip_equal(x, y)?`
  makes both writable. `(@borrow_mut a), b` and `(@borrow_mut a), (b)` mark only `a`.
  For indexed updates use `for i, (@borrow_mut item) in items`. The index is read-only.
  Ungrouped `@borrow_mut a, b` is an error.
- Elements are readonly borrows by default, following shallow access rules.
  Iteration does not copy whole structs, move owners, or retain shared references.
- `for @borrow_mut element in collection` grants exclusive mutable access to
  each actual element when permitted by the source/element qualifiers. Reject
  conflicting access and retaining a mutable element borrow into a later iteration;
  this mode cannot override immutable or readonly targets.
- Keep backing storage valid throughout traversal. Reject resizing, removal, or
  destruction during iteration; retained views also follow normal lifetime checks.
- Built-in iteration uses its normal termination check to yield valid elements,
  without a per-element `Result` or a heap-allocated iterator object.

A range saves its endpoint once. Every arm of a conditional index must be
safe. The following loop works in either direction. If a call in the loop
could shrink the list, guard the index against the current length before use.

```atl
@no_heap
func number(@borrow_mut items List<usize>, reverse bool) {
	for i in 0..items.len {
		pos := reverse ? items.len - 1 - i : i
		items[pos] = i
	}
}
```

```plaintext
func reset_positions(@borrow_mut positions Position[]) {
    for @borrow_mut position in positions {
        position.x = 0
        position.y = 0
    }
}
```

### Generic sources and cursors

Import `Iterable<T>` from `std.iter` to require one binding. Maps yield
values and strings yield Unicode scalars. `KeyValueIterable<K, V>` also
requires the first binding. A map supplies its key. A sequence supplies
a `usize` position, so a string satisfies `KeyValueIterable<usize, Rune>`.

```atl
from std.iter import Iterable

@pure
func total<C Iterable<int32>>(@borrow source C) int32 {
	var sum int32
	for item in source {
		sum = unchecked(sum + item)
	}
	return sum
}
```

A source marked `@iter_cursor(cursor)` creates a fresh cursor once per
loop. Its readonly factory returns a record with a public `next() Step<T>`
method. `for item in source` and `for item in source.cursor()` both
request one item per test. A named cursor resumes at its current position.
`break` leaves the next item untouched. In `for i, item in cursor` the
`usize` ordinal starts at zero for each loop and advances on `continue`.
Put `@iter_index(offset)` on the cursor struct to supply a position instead.
ATL calls its `@pure func offset() usize` immediately before each `next()`,
including the final test, only when the loop requests an index.

`Step<T>.Item(@borrow T)` copies plain values. For a view, declare
`func next() @borrow(this) Step<string>`. The step and its extracted string
borrow the cursor. Finish using them before advancing it. An inline cursor
can update its own position while its `@readonly` input stays borrowed.
For a copyable local cursor, `preview := cursor` copies the position and
retains its inputs. Use `@borrow_mut shared := cursor` to advance the original.

```atl
from std.generics import Any
from std.iter import Iterator, Step

struct Countdown {
	var left usize

	@no_heap
	func next() Step<usize> {
		if this.left == 0 {
			return Step<usize>.End
		}
		this.left -= 1
		return Step<usize>.Item(this.left)
	}
}

func remaining<T Any, I Iterator<T>>(@borrow_mut cursor I) usize {
	var n usize
	for cursor.next() is .Item(item) {
		unchecked(n++)
	}
	return n
}
```

`remaining(cursor)` infers `T` from `next`. `Step<int32?>.Item(null)`
is an item. Only `.End` terminates the cursor. For `TryIterator<T>` use
`for cursor.next()? is .Item(item)` inside a function returning `Result`.
A loop pattern needs two variants and an empty exit variant. Use an
exhaustive `switch` inside `for { ... }` for states such as `Item`,
`Pending` and `Closed`.

## Maps

A nonempty const map infers its type without an import. Import `FrozenMap`
when spelling the type, including for an empty map. Entries live in static
storage and iterate in declaration order. A missing key returns
`CommonError.NotFound` from indexing and `null` from `find(key)?`.

```atl
from std.collections.frozen import FrozenMap

const commands := {"run": 1, "stop": 2}
const empty FrozenMap<string, int32> = {}

@pure
func lookup(table FrozenMap<string, int32>, key string) Result<int32> => table[key]
```

Import `Map` from `std.collections.map`. Keys can be integers, enums, booleans
or strings. Values can be plain values or strings. `Map<string, int64>.new()?`
creates an empty owner. Use `defer counts.destroy()` as for lists.

- `counts[key]? = value` inserts or replaces. The map copies string inputs.
- `count := counts.entry(word, 0)?` borrows the stored value, inserting the
  initial value only on a miss. Plain values are writable in place. Strings
  stay readonly. Finish using the borrow before mutating the map again.
- `counts[key]` returns a result with `CommonError.NotFound` for missing keys.
  A returned string borrows the map. `counts.find(key)?` gives a nullable index.
- `for key, value in counts` and `for key, value in counts.entries()` walk
  pairs. A single binding iterates values. Use `C KeyValueIterable<K, V>`
  when a generic function requires both bindings.
  `@iter_map(keys, values)` names readonly methods returning slices borrowed from
  the receiver. `@iter_view(values)` uses integer indices for a two-binding loop.
  Sparse tables can use `@iter_sparse_map(keys, values, mask)`. A pure method such as
  `func mask(first usize) uint16` selects the next 16 slots, low bit first.
  The unsigned result width sets the stride. Bits beyond either selected
  view are ignored. The methods may be private.
- `keys()` and `values()` borrow dense views in matching order. `remove(key)?`
  reports whether a key existed and can move the last pair into the gap.
- A struct or class can declare `@operator(index)` on a readonly method
  taking a key, and `@operator(set)` on a mutable method taking a key and
  value. The method names are arbitrary. Plain returns (`T` or `void`)
  need no error handling. A `Result` keeps its declared errors.
  `@requires(key < this.my_length)` can impose a compile-time constraint.
  `@operator(len)` supplies `x.len` independently. Its contracts apply to
  that expression too. For example, `@ensures(return == this.count)` lets a
  guard on `x.len` establish the same fact about `x.count`. Use `x.view().len`
  for the projected length when the two differ.

Use `SparseTable<T, Row>` from `std.collections.maps.sparse` for a growing
range of integer IDs. `Row` defaults to `usize`. A `uint8` row saves space
and allows 255 live entries at any valid IDs. A new entry beyond that
limit returns `Overflow` without changing the table.

`StringTable<T>` and `ByteTable<T>` intern keys in insertion order.
IDs start at one. `find` returns zero for an absent key. The default
comparison is exact. Import `AsciiFold` from `std.collections.keys` for
`StringTable<T, AsciiFold>` to match ASCII letters regardless of case
and retain the first spelling. A custom `ByteKeys` policy must give
equal keys the same hash.

Use `GroupedMap` from `std.collections.maps.grouped` for grouped probing
with dense iteration. `reserve(n)` budgets for `n` live rows including any
deleted slots that cannot be reused. Cloning keys or values may still allocate.
`FlatMap` from `std.collections.maps.flat` keeps
plain values in their hash slots. It favors lookup and repeated deletion
over scanning sparse tables. Treat indices from `find` as valid until the
next mutation. Its `keys()` and `values()` views skip vacant slots with
`@iter_sparse_view(slots, mask)`. In `for slot, key in map.keys()` the
index is the original slot. Neither hash order nor `hash.table(text)` is stable storage.

For `byte[N]` with `N <= 32`, `.match_mask(value)` compares each byte to
one value, `.compare_mask(other)` compares two arrays of the same length
and `.high_mask()` tests each byte's high bit. Bit `i` of the returned
`uint32` is the result for byte `i`. Higher bits are zero.

For an owning `Pool<T>`, call `pool.reserve_additional(n)?` before handing
over resources. Then `pool.add_reserved(move(value))?` never grows the
columns. Like `add`, it consumes the owner even on error. It reports
`CapacityExceeded` if storage is full.

## Strings

- `string` is the global alias for `String` from `std.text`. Both hold
  valid UTF-8. A literal has static storage. `@owned string`
  uses normal move and cleanup rules. Substrings borrow the original storage.
- `b"\xffA"` is a `byte[2]`. `string.from_utf8(data)?` validates and borrows
  bytes. `move(buffer).take_string()?` validates and transfers storage.
  `move(text).take_bytes()` transfers it back. Use `StringBuilder` from
  `std.text` to build valid text incrementally.
- `text.len` counts bytes. `for offset, rune in text` yields a byte offset
  and a `Rune` with `point` and `width`. In `"A計🌊"` the offsets are 0, 1
  and 4. Use `text.view()[i]` or `for b in text.view()` for individual bytes.
- `std.text.utf16` counts code units for protocols that use those offsets.
  `utf16.length("A計🌊")` is 4. `utf16.slice(text, offset, count)?` and
  `utf16.byte_offset(text, units)?` reject a split surrogate pair.
  Use `encode` and `decode` for `uint16` buffers, or `Decoder.write` and
  `finish` for chunks.
- `text[start..end]` requires ordered, in-bounds offsets and proof of
  `text.is_boundary(start)` and `text.is_boundary(end)`. For dynamic offsets
  use `.slice(start, end)?` or `.get_slice(start, end)`. `prefix` and `drop`
  omit a partial scalar at the cut.
- Import `AsciiString` and `AsciiChar` from `std.text` for ASCII. Literals
  are checked at compile time. `AsciiString.parse(text)?` and
  `AsciiString.from_bytes(data)?` validate and borrow the input.
  Indexing and iteration yield `AsciiChar`, a `uint8` restricted to 0..127.
  Use `AsciiChar.parse(b)?` for an unknown byte and `byte(c)` to widen.
  `AsciiString.take_while(data, valid)` borrows the longest matching prefix.
  Its `@pure` predicate receives an `AsciiChar`. A non-ASCII byte ends the
  scan before the predicate runs.
- `chars.view_as<byte>()` borrows the underlying representation of an
  `AsciiChar` slice or fixed array without a scan. This works for distinct
  integers and their exact underlying types. The view is read-only.
- `FixedString<N>` stores exactly N UTF-8 bytes inline. `FixedAsciiString<N>`
  stores N ASCII characters. Both come from `std.text`. Use a typed literal
  (`const tag FixedAsciiString<4> = "HTTP"`) or `.parse(text)?` for input.
  A user type can declare a pure static `@operator(literal)` taking a string
  and returning the type. Its contracts also apply to literals.
- `StringBuffer<CAP>` and `AsciiBuffer<CAP>` keep a variable-length prefix
  inline. `.text()` lends it. An append exceeding capacity returns
  `CapacityExceeded` without writing a partial value.
- `.clone()` explicitly copies text into independent owned storage and returns
  `Result<@owned string>`. No implicit cloning, allocation, or reference counting when
  assigning/passing a view.
- `text.index_of(needle)` returns an optional byte offset. `contains` tests
  presence. An empty needle matches at zero.
- `if pair := text.cut("=")` borrows `pair.before` and `pair.after` around
  the first match. `cut_prefix` and `cut_suffix` return the remaining text.
  All three return `null` on a miss. An empty result is still a match.
- `count_byte(b)` counts matching bytes. `count(text)` counts
  non-overlapping matches. The empty string matches before the first
  scalar and after each scalar.
- Use `for line in text.lines()` for LF or CRLF lines, `.fields()` for runs
  between Unicode whitespace, and `.split(sep)` to retain empty fields.
  `.split("")` yields one substring per scalar.
  `.trim_start()`, `.trim_end()` and `.trim_space()` use Unicode White_Space.
  For ASCII protocols use `.fields_ascii()` and `.trim_ascii()`.
  The element type follows the input (`string` or `AsciiString`).
  A loop consumes the cursor. Loop over
  `parts.cursor()` to leave the original position intact.
- On a cursor, `parts[i]` and `parts.get(i)` scan from the current position
  and return `null` for a missing part. `parts.at(i)?` reports `Bounds`.
  Lookups, `count()`, printing, and `join(separator)?` leave the cursor in place.
- For repeated indexing, `to_array()?` builds a `StringArray<T>` of borrowed
  views. Each lookup takes constant time. Use `.get(i)` or `.at(i)?` for
  dynamic indices and `[i]` for a proven index. On either a cursor or an
  array, `.clone()?` produces an independent `List<@owned T>`.

```atl
parts := "red,,blue".split(",")
println(parts)     // ["red", "", "blue"]
println(parts[1])  // empty string
println(parts[3])  // null
scoped colors := parts.to_array()?
for i in 0..colors.len {
	println(colors[i])
}
```

### Interpolation

`f"user:{id}"` returns `Result<@owned string>`. Use `?` or handle the result.
A failed write frees the partial output and returns the first `CommonError`.
No placeholder becomes application data.

```atl
scoped key := f"user:{id}"?
cache.set(key, value)?
```

- To reuse a `bytes` buffer, call `buffer.write("user:", id)?`. Values
  append without separators. A failed write leaves earlier output intact
  and skips evaluation of the remaining arguments.
- `print` writes consecutive values. `println` and `eprintln` add spaces
  between them and a final newline. All three ignore individual formatting
  errors and continue with the next value.
- Import `ReprWriter` from `std.text.format` to define
  `@readonly func repr(@borrow_mut out ReprWriter) Result`. Its
  `out.write(...)?` streams mixed values in order, stopping at the first
  failure. For a custom destination, pass `ReprWriter{sink: buffer}`
  where `buffer` implements `func append_text(text string) Result`.
- `log(f"score {score}"?)` borrows the temporary until the end of the
  full expression, including early exits. An owning parameter takes it over.
  Named owners require ordinary cleanup or transfer.
- Plain literals do not interpolate. Use a serializer for round trips.

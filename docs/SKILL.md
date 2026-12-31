---
name: artoria-lang
description: Artoria (ATL) programming language skill for agents.
---

## Find API first
`atl inspect List` shows its declaration, public members and import. `atl inspect List.append` drills into one signature. `atl inspect -source string.split` prints the body. `atl inspect sqlite` suggests names on a miss. Follow with `atl inspect std.database.sqlite3.Database`. Use `-search fragment` for case-insensitive substring search, `-limit 5` to save context, `-std` for SDK, `-root src` for live project sources, `-root path/file.atl -all` for private declarations too. Use `-json -exact` for automated lookups. Match build flags (`-target linux-amd64`, `-debug`, `-D FEATURE`). Inspect reads declarations. Check real calls with the compiler.

`atl check main.atl`, `atl run main.atl -- args`, `atl build -release -O2 -o app main.atl`. In `atl.mod` put `module demo`, then dependencies like `require ../tools` on separate lines. `demo.ui` maps to `ui.atl` or `ui/export.atl`. Pick one. `from demo.ui import Window as Panel`, `import demo.ui` then `ui.Window`, `from demo.ui export Window`. Globals include `List`, `string`, `bytes`, `Result`, `Error`, numeric types and `println`.

## Compiling code
```atl
from std.collections.map import Map

func report(text string) Result {
	scoped counts := Map<string, usize>.new()?
	for word in text.fields() {
		count := counts.entry(word, 0)?
		count = checked(count + 1)?
	}
	for word, count in counts {
		println(f"{word}: {count}"?)
	}
}

func main() int32 {
	switch report("one two two") {
		case .Success:
			return 0
		case .Err(err):
			eprintln(err)
			return 1
	}
}
```

Compiler very strict (it won't compile your code if it can't prove it's safe). Indentation always tab.

`func main()` also works (status 0). `x := expr` infers. `var n usize = 0` fixes type. ASCII identifiers. Avoid shadowing, including parameter vs field even in static methods. Access fields with `this.field`. Use `=> expr` for one-expression functions. `type Id = int32` is transparent, `type Id int32` distinct. Every generic parameter needs a bound, e.g. `T Any` from `std.generics`, `const N usize`. Interfaces match structurally. Combine constraints with `&` or `|`, alias long ones.

`T?` is optional (nullable). Unwrap with `if x := opt { ... }` or `opt ?? fallback`. `Result<T>` defaults to CommonError, `Result` to void success. Propagate failures with `?` or switch exhaustively. Return plain success or `return_err CommonError.Bounds` (import `CommonError` from `std.errors`). With `Result<T, Error>` handle ownership too, e.g. `err.destroy()` after printing. Forward a matching Result directly. Never silently drop errors.

## Make the proof local
```atl
from std.contracts import requires
from std.errors import CommonError

@requires(i < data.len) @pure
func read(data byte[], i usize) byte => data[i]

@pure
func twice(data byte[], i usize) Result<byte> {
	if i >= data.len {
		return_err CommonError.Bounds
	}
	return checked(read(data, i) * 2)
}
```

Declare proven effects. `@pure` excludes heap and mutable external state.
`@comptime` requires compile-time evaluation.
Use `@requires` for entry, `@always` throughout, `@ensures` on success (including `return` and `old(this.len)`).
Guards before access beat repeated checks. For recursion prove a finite decreasing budget on every cycle. Inspect `atl stack-report path` when debugging stack bounds.

`T[N]` fixed, `T[]` slice, `.len` and indices `usize`. Brackets on contiguous storage need proof, including half-open `data[a..b]`. For dynamic input use `.at(i)?`, `.at_mut(i)?`, `.get(i)` (optional), `.slice(a, b)?`, `.set(i, value)?`.
Prefer `for i, value in data` or `for i in usize(0)..data.len`. Zip explicitly with `zip_shortest` or `zip_equal`. Keep integer types consistent. Prove arithmetic fits, else `checked(expr)?`. Use `unchecked(expr)` only for intended wrapping. `**` power, `^` XOR. **DO NOT** abuse `unchecked`, it should **NOT** be used as a escape-hatch.

## Own or borrow
```atl
func labels(input string) Result<@owned List<@owned string>> {
	pending out := List<@owned string>.new()? // heap allocations may fail (OutOfMemory can be handled)
	for part in input.split(",") {
		out.append(part.clone()?)?
	}
	return move(out)
}
```

`scoped names := labels("a,b")?` destroys on block exit. `pending` cleans up on errors and permits transfer on success (you **SHOULD** handle the success path).
`move(x)` consumes x.
`@owned` for resources, plain values copy.
`@borrow` readonly view, `@borrow_mut` exclusive. No mutation or destruction while a derived view is still used. Tie returned views to sources, e.g. `func head(s string) @borrow(s) string => s.prefix(1)`. Destructors MUST have `@no_heap`. Call fallible `close()?` or `finish()?` explicitly.

`string` is UTF-8. `for offset, rune in text` yields byte offset and scalar. `text.view()` reads bytes, `string.from_utf8(data)?` validates, `b"\xff"` is binary.
`bytes` aliases `List<uint8>`. `.lines()`, `.fields()`, `.split(",")` are lazy. `.to_array()?` indexes borrowed parts, `.clone()?` takes independent storage.

## Check the SDK before adding dependencies
`std.text` StringBuilder, AsciiString, AsciiChar, FixedString.
`std.collections.map` Map
`std.collections.order` sort, stable_sort, argsort. Also bitset, queue, soa.
`std.math.decimal` Decimal.parse, rounding.
`std.math.statistics` reductions.
`std.fs.path` Path.read_text, write_atomic.
`std.os.process` Command.
`std.cli` Parser.
`std.concurrent` gather.
`std.net.http` Client, `std.net.http.server`, `std.net.websocket`, TLS, proxies.
`std.compress` gzip/zlib/zstd, `std.archive.zip`.
`std.encoding` json, binary, protobuf, base64, hex.
`std.database.sqlite3` native ATL, parameterized SQL, transactions and WAL.

```atl
from std.database.sqlite3 import Database, Value
import std.encoding.json

@json.json_serializable
struct Record {
	@json.json_field var id int64
}

func save(input string) Result {
	scoped db := Database.memory()?
	row := json.decode<Record>(input)?
	db.execute("CREATE TABLE events(id INTEGER)")?
	db.execute("INSERT INTO events VALUES (?)", Value.Integer(row.id))?
	db.close()?
}
```

## Allocation failures
Two kind:
Heap allocation: normal error handling on runtime.
Stack storage: stack limits proven at compile time. (can use compiler-enforced `@stack_limit`).

## Compiler-enforced contracts/relations

The compiler has flow-sensitive static reasoning.

Example by usage:
```atl
from std.contracts import always, requires, ensures // these are NOT decorative! the compiler ACTUALLY reasons about them, they participate in other strict enforcements/checks and optimizations

@always(len <= capacity && capacity <= max_elements<T>()) // always enforced
struct List<@owned T Any> {

	@ensures(this.capacity == initial_capacity && this.len == 0) // enforced at the time of func return
	func new(initial_capacity usize = 0) { ... }


	@always(T is BulkElement) // always enforced **FOR THIS** method only
	@requires(items.len <= this.capacity - this.len) // enforced at the moment of calling this func
	@ensures(this.len == old(this.len) + items.len && this.capacity == old(this.capacity)) // at the return
	@inline // hints to the compiler to inline this func
	@no_heap // enforces the func to not use any heap allocation 
	func extend_reserved(items T[]) { ... }

	@ensures(this.len == old(this.len) + 1) // use old(field) for richer relations (compiler-recognized)
	@retains(this, value) // tells the compiler that the list stores value, so any borrows it contains must remain valid while retained by the list 
	func append(value @owned T) Result { ... }
}
```

`@borrow(this)`: The returned value borrows from this.
`@depends(source)`: The returned value is owned but depends on source.
`@retains(this, value)`: An already existing object acquires dependencies from value.
`@releases(this)`: all retained element borrows have been released (even though `this` itself and its backing allocation are still alive).

## Test
`*_test.atl` with `@test` on a zero-argument function, e.g. `@test @pure func example() Result => assert(twice(b"\x06", 0)? == 12)`.
Run `atl test -jobs 4 tests`, add `-force` to bypass cached successes, `-verify-ir` to check compiler output.
For compiler tests import `std.testing.compiler`, put the controller before `#fixture`, the subject after.
Use `@build` for target/profile/optimization and reports, `name_of` from `std.generics` to reference declarations.
`DiagnosticPair` checks rejection with `#expect-error` and acceptance with `#ifdef ACCEPT`. Comments stay inert.

# Tagged unions and matching

`enum` keeps its integer representation. A `oneof` is a closed type with
exactly one active variant. It supports methods and generics. No inheritance.

```atl
oneof DownloadState {
	@default
	Pending
	Downloading(received, total uint64)
	Finished(path string)
	Failed(message string)

	@pure
	func has_failed() bool => this is DownloadState.Failed

	@pure
	func label() string => switch this {
		.Pending => "pending",
		.Downloading => "downloading",
		.Finished => "finished",
		.Failed => "failed",
	}
}

initial := DownloadState.Pending
started := DownloadState.Downloading(0, 500)
current := DownloadState.Downloading(received: 100, total: 500)
done := DownloadState.Finished("game.pak")
```

`done.variant_name()` returns the static string `"DownloadState.Finished"`
without reading or moving the payload. Import `OneOf` from `std.generics`
to write `func label<T OneOf>(@borrow value T) string => value.variant_name()`.
`done.variant_tag()` returns the current layout tag as `usize` without needing
a name table. Tags can change as cases change. Use explicit codes for storage
or a wire protocol.
Formatting uses a declared `repr` first. Otherwise it displays the case name.

- Outside switch arms, qualify variants with the type name. Empty variants
  take no parentheses. Payloads use parentheses with a single unnamed type
  or ordinary named parameters. Use a separate struct for complex payloads.
- A valid `@default` variant allows declarations without an initializer.
  Otherwise require initialization. Declaration order never chooses a default.
  `DownloadState?` starts as `null`, distinct from `DownloadState.Pending`.

Construction and matching may omit trailing payloads resolved to `void`.
For `oneof Mutation<T Any = void> { Add(id uint64, extra T) }`, use
`Mutation.Add(42)` and `if m is Mutation.Add(id)`. With `Mutation<int32>`
both fields are required. A zero-sized struct remains a distinct payload.

## Matching

```atl
if state is DownloadState.Failed(message) {
	println(message)
}

switch state {
	case DownloadState.Downloading(received, total):
		update_progress(received, total)
	case DownloadState.Finished(path):
		open_download(path)?
	default:
		return
}
```

- Evaluate the subject once. A qualified variant alone tests its identity.
  Parentheses bind payloads in declaration order, scoped to the matching arm
  or successful branch. Access requires proof of the active variant.
- A payload pattern can itself match a variant, as in
  `.Err(LoginError.Floodwait(delay))`. Try arms in source order. A later
  `.Err(err)` covers all remaining failures. Check coverage through nested
  patterns so matching one payload case never covers the entire outer variant.
- Use `switch subject { pattern => expression, ... }` wherever a value is
  expected. Only the selected arm runs. Arms must produce compatible values.
  Parenthesize constants that share an arm, as in
  `(4, 6, 9, 11) => 30,`. Use separate arms for variant patterns.
  In `return switch` or a function body after `=>`, an arm may forward a
  `Result<T>` or return its success value `T` under the usual return rules.
- Only switch arms allow leading-dot shorthand for enum members and `oneof`
  variants. Resolve a pattern against the subject type and an arm value
  against the expected result type. For an expression both types must already
  be known. Qualified names always work. Never guess a type from a member name.
- Require exhaustive switch expressions and exhaustive statements on `oneof`.
  Diagnose missing variants, duplicate cases and unreachable arms. A statement
  can use `default` for the remaining cases. Arms never fall through.
  Use `is` for a single test. Neither form consumes the subject by default.
- In a switch expression, `_` is the default arm. It covers every remaining
  value. Inside a payload pattern, `_` skips a binding, as in
  `DownloadState.Downloading(received, _)`. Skipping a binding preserves
  ownership obligations.

```atl
@pure
func failed(state DownloadState) bool => switch state {
	.Failed => true,
	_ => false,
}
```

## Ownership

- `is` and ordinary `switch value` inspect the active variant. Plain bindings
  follow value semantics. Owned payloads bind as readonly borrows. Preserve
  lifetime dependencies and reject replacement while a borrow is live.
- `case .Log(@borrow_mut data)` lends one payload in place. Use
  `switch @borrow_mut state` to lend all writable bindings. An explicit
  `@borrow` requests readonly access. Shared fields and strings stay readonly.
  These borrows last through the matching branch. The subject must have
  stable storage and cannot be moved or replaced during the borrow.
- A string switch borrows its subject. Give a new owner a scope first,
  e.g. `scoped copy := name.clone()?`, then `switch copy { ... }`.
- `switch move(value)` consumes the union. Each arm takes responsibility for
  its owned bindings. Reject an ignored binding or fallback that would lose
  an owner. Borrowed payloads remain borrowed. A consumed variable must be
  reinitialized before use.
- Plain unions allow assignment. Before replacing an owning union, move it
  or explicitly call `destroy()` to release the active payload. A scheduled
  destruction still prevents a conflicting move or replacement.

```atl
oneof Input {
	Empty
	Text(@owned string)
}

func show(@owned input Input) {
	if input is Input.Text(text) {
		println(text) // borrowed
	}
	input.destroy()
}

@no_heap
func take_text(@owned input Input) @owned string? {
	switch move(input) {
		case .Empty:
			return null
		case .Text(text):
			return text
	}
}
```

## Storage

- Share payload storage and track the active variant. Construction and
  matching require no allocation or reflection.
- Choose the smallest sufficient tag, accounting for alignment. Reuse an
  invalid representation only when the type guarantees it is unavailable.
  A nullable union can use a spare tag for absence. Avoid constructing a
  temporary when control flow already determines the variant.

## Protobuf metadata

```atl
from std.encoding.protobuf import protobuf_message, protobuf_group, protobuf_field

oneof Choice {
	@protobuf_field(number: 8) Name(@owned string)
	@protobuf_field(number: 9) Index(int32)
}

@protobuf_message
struct Child {
	@protobuf_field(number: 1) var id uint64
}

@protobuf_message
struct Packet {
	@protobuf_field(number: 1) var id int32
	@protobuf_field(number: 2) var child Child?
	@protobuf_group var choice Choice?
}
```

The group slot has no field number. Its annotated variants share the
message's field numbers. A second field numbered 8 in `Packet` conflicts
with `Choice.Name`. `Child` starts a separate message and can reuse 1. The group slot is nullable. Variant payloads are
non-nullable. `null` encodes no member. A selected zero or empty string still
encodes a present member. Decoding a different member replaces the previous one.
Repeated occurrences of the same message-valued member merge.

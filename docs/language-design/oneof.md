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

    func has_failed() bool {
        return this is DownloadState.Failed
    }

    func label() string {
        return switch this {
            DownloadState.Pending => "pending",
            DownloadState.Downloading => "downloading",
            DownloadState.Finished => "finished",
            DownloadState.Failed => "failed",
        }
    }
}

initial := DownloadState.Pending
started := DownloadState.Downloading(0, 500)
current := DownloadState.Downloading(received: 100, total: 500)
done := DownloadState.Finished("game.pak")
```

- Outside switch arms, qualify variants with the type name. Empty variants
  take no parentheses. Payloads use parentheses with a single unnamed type
  or ordinary named parameters. Use a separate struct for complex payloads.
- A valid `@default` variant allows declarations without an initializer.
  Otherwise require initialization. Declaration order never chooses a default.
  `DownloadState?` starts as `null`, distinct from `DownloadState.Pending`.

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
  This form also applies to existing switch subjects such as integers and strings.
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
func failed(state DownloadState) bool {
    return switch state {
        .Failed => true,
        _ => false,
    }
}
```

## Ownership

- `is` and ordinary `switch value` inspect the active variant. Plain bindings
  follow value semantics. Owned payloads bind as readonly borrows. Preserve
  lifetime dependencies and reject replacement while a borrow is live.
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

@protobuf_group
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
    var choice Choice?
}
```

The group declaration explicitly selects its variants. Its slot has no field
number or extra annotation. Use `@deep_unique` on the number property to check
the variants alongside ordinary fields in the same message. A second field
numbered 8 in `Packet` conflicts with `Choice.Name`. `Child` starts a separate
message and can reuse 1. The group slot is nullable. Variant payloads are
non-nullable. `null` encodes no member. A selected zero or empty string still
encodes a present member. Decoding a different member replaces the previous one.
Repeated occurrences of the same message-valued member merge.

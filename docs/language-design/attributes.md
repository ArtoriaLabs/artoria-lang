# Imported attributes and static metadata

```atl
import std.encoding.json

@json.json_serializable
struct Player {
    @json.json_field(name: "player_id", required: true)
    var id uint64

    @json.json_field
    @owned var username string

    @json.json_field(omit_empty: true)
    var level uint32

    var session uint64
}
```

Only marked fields participate. `json.encode(player)?` and
`json.decode<Player>(bytes)?` share the library's codec. Neither reads
`session` from the wire. Module aliases and selective imports work too.
The declaration determines an attribute's identity, so unrelated packages
can use the same spelling.

## Define a projection

```atl
import std.attributes as meta

@meta.attribute(usage: meta.AttributeUsage.structure)
struct pair {}

@meta.attribute(
    usage: meta.AttributeUsage.field,
    owner: pair,
    kinds: meta.FieldKinds.uint32,
)
struct word {
    @meta.range(min: 0, max: 1) @meta.unique
    var index int64
}

@pair
struct Point {
    @word(index: 1) var y uint32
    @word(index: 0) var x uint32
    var cache uint32
}

@no_heap
func pack(view meta.RecordView) Result<uint64> {
    var bits uint64
    for field in view.fields<word>() {
        shift := field.attribute.index == 0 ? uint64(0) : uint64(32)
        bits = bits | (field.value().as_uint64()? << shift)
    }
    return bits
}

@inline
func encode<T>(@borrow value T) Result<uint64> {
    return meta.read<word>(value, pack)
}
```

An attribute is a non-generic struct of immutable properties. It cannot be
constructed, stored in a user field or declared as an ordinary variable.
`AttributeUsage` combines `structure`, `class_type`, `union` (oneof), `field`,
`variant`, `function` and `method`. `record` combines structs and classes.
`owner` requires an enclosing marker. `kinds` restricts the selected fields.
`values: true` also permits standalone values such as a JSON list.

Supply named constant arguments, including imported constants and checked
constant expressions. Integers, booleans, floats, static strings, enums and
bitflags are supported. Each property needs an argument, a default or one
of these imported compiler facts.

| Property marker | Value |
| --- | --- |
| `@field_name` | Source name unless explicitly overridden |
| `@field_index` | Zero-based declaration index, including unmarked instance fields |
| `@type_name`, `@function_name` | Name of the target |
| `@field_type`, `@return_type` | `FieldType` with kind, size, ownership and element details |

Only `@field_name` accepts an override. Inspect nested optional and list
layers with `element()`. A type fact grants no access to unrelated members.
Names cost no storage unless requested.

## Compile-time constraints

Import constraints from `std.attributes` and place them on properties.

- `@range(min: 1, max: 100)` includes both integer endpoints.
  `@exclude_range` reserves an interval.
- `@unique` compares the effective fields of one record, including explicitly
  grouped alternatives. Properties with the same `group` form a tuple.
  Separate groups are independent. Nested records have their own keys.
- `@accepts(kinds: meta.FieldKinds.scalar, repeated: true)` allows a true
  option only on a list of scalars. Other filters include `element` and
  `nullable`. Use `when: value` for a specific option value and `exact: true`
  to require that value whenever the shape matches.
- `@conflicts(with: marker.property)` excludes two enabled boolean options
  on the same attribute or its owner. Defaults count.

## Field groups

A library can declare an empty marker with `@group_of`. Its argument
must be an attribute that accepts both fields and variants.

```atl
@meta.attribute(
    usage: meta.AttributeUsage.field | meta.AttributeUsage.variant,
    owner: protobuf_message,
)
struct protobuf_field {
    @meta.unique var number uint32
}

@meta.group_of(protobuf_field)
struct protobuf_group {}

oneof Destination {
    @protobuf_field(number: 10) Player(uint64)
    @protobuf_field(number: 11) Guild(uint64)
}

@protobuf_message
struct SendMessage {
    @protobuf_group var destination Destination?
    var cached_destination Destination?
}
```

Only `destination` contributes alternatives to the message. A group
requires a nullable oneof whose variants each have the selected attribute
and one singular, non-nullable payload. A field or another group in the
message cannot reuse 10 or 11. Removing `@unique` permits duplicate keys
without changing which fields participate. The unmarked cache is ignored.

## Access and lifetime

`meta.view<word>(point)` borrows a value. `view_mut` requires exclusive
access. Field and value views inherit the borrow. Read `field.attribute`
and `field.value()` inside `view.fields<word>()`. A mismatched projection
selects no fields. Use `meta.matches<word>(view)` to reject a mismatch and
`meta.options<word>(view)` to read the optional enclosing marker.

Mutable fields support checked setters and list appends. They validate
ranges, enums, flags and ownership before replacing values.
`meta.create<T, word>(bytes, fill)` initializes a fresh value and calls
`func fill(@borrow_mut view meta.MutableRecordView, bytes string) Result`.
Failure cleans up partially initialized owners. Structs with defaultable
owning fields get automatic construction and destruction. A custom
lifetime requires both `new` and `destroy`.

For an existing instance, `meta.replace(view, bytes, fill)?` parses into
scratch storage and commits selected fields on success. The standard
`decode_into` functions use this path. Hidden state survives replacement.
Unsupported initialization and readonly writes are rejected.

## Callable and record catalogs

```atl
type Handler = func(@borrow_mut ctx Context) Result

@meta.attribute(usage: meta.AttributeUsage.function, signature: Handler)
struct route {
    @meta.unique(group: "http") var path string
    @meta.unique(group: "http") var method Method = Method.get
}

@route(path: "/users", method: Method.post)
func create(@borrow_mut ctx Context) Result {
    ctx.create_user()?
}
```

The compiler checks parameter types, ownership modes and results when
applying `@route`. A signature is required to call an entry. Import the
handler module explicitly and use `const routes = meta.functions<route>(handlers)`.
Each entry exposes `entry.attribute` and `entry.function`. The selected
public declarations share one uniqueness scope. GET and POST can reuse
a path. A duplicate GET fails. `meta.methods<action>(Store)` selects
unbound methods with an explicit first receiver.

```atl
import std.encoding.protobuf as pb
import app.protocol

const packets = meta.records<protocol.packet, pb.protobuf_field>(protocol)
```

A record entry exposes its marker and `entry.record`. Omit the second
type argument for layout information alone. With a writable projection,
`record := pb.decode_dynamic(entry.record, bytes)?` creates a
`DynamicRecord`. Use `record.view()` and `defer record.destroy()`.

## Code and data

Attributes never change instance layout. The linker retains reachable
tables and handlers. The compiler shares equivalent layouts and uses
relative references to immutable data. Reading metadata needs no startup
registration or heap allocation. Decoding owned values can allocate.

Keep a single implementation over views. Direct `@inline` forwarding
through `read` or `create` avoids a generic codec body per type. A catalog
shares the dispatch path as well. The standard codecs use descriptors.
Handwritten code and external generators can use `std.encoding.json.wire`
and `std.encoding.protobuf.wire` for selected hot messages.

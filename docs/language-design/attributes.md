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

JSON operations accept an optional per-call limit, for example
`json.decode<Player>(bytes, max_depth: 16)?`. Each open object or array
counts once, including unknown members and raw fragments. The default and
ceiling are 96. A limit outside 1–96 returns `CommonError.InvalidArgument`.
Deeper input or output returns `CommonError.CapacityExceeded`. The same
rules apply to `decode_into`, dynamic records and `wire.read_value`.

JSON and INI encode byte buffers using standard padded Base64. For standalone
data, import `std.encoding.base64`. Use `base64.encode(data)?` for a string or
`base64.append_encoded(out, data)?` to append to an existing byte buffer.
`base64.decode(text)?` returns owned `bytes` and rejects invalid characters,
incorrect padding and nonzero trailing bits.

## Define a projection

```atl
import std.attributes as meta
from std.generics import Any

@meta.attribute(usage: meta.AttributeUsage.structure)
struct pair {}

@meta.attribute(
	usage: meta.AttributeUsage.field,
	owner: pair,
	kinds: meta.FieldKinds.u32,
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
func pack(view meta.RecordView<word>) Result<uint64> {
	var bits uint64
	for field in view.fields() {
		shift := field.attribute.index == 0 ? uint64(0) : uint64(32)
		bits = bits | (field.value().as_uint64()? << shift)
	}
	return bits
}

@inline
func encode<T Any>(@borrow value T) Result<uint64> {
	return meta.read<word>(value, pack)
}
```

An attribute is a non-generic struct of immutable properties. It cannot be
constructed, stored in a user field or declared as an ordinary variable.
`AttributeUsage` combines `structure`, `class_type`, `union` (oneof), `field`,
`variant`, `function` and `method`. `record` combines structs and classes.
`owner` requires an enclosing marker. `kinds` restricts the selected fields.
`values: true` also permits standalone values such as a JSON list.

Use `meta.attribute_of<Packet, layout>().key` to read one declared
property at compile time, including on a specialized type. A missing
annotation is a compile error. A direct property read needs no record
instance or catalog. Binding the whole annotation gives a read-only view.
`meta.field_index_of(Packet.payload)` returns the same zero-based `usize`
position as `@field_index`. Use the declaring type. Visibility still applies.

Attribute arguments are constants. They can use imported constants,
checked expressions and compile-time calls. On a generic record,
`@layout(key: T.code())` or a field's `@slot(id: BASE)` is evaluated
with the concrete type or constant argument. Each specialization must
satisfy the same range, uniqueness and conflict checks. Integers,
booleans, floats, static strings, enums and bitflags are supported. Each property needs an argument, a default or one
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
  on the same attribute or its owner. Defaults count. For a grouped
  variant, the compiler checks the owner at each field that selects it.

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

`meta.view<word>(point)` returns a borrowed `RecordView<word>`. The
phantom argument fixes the type of `field.attribute` in `view.fields()`.
A different marker fails type checking. `meta.options(view)` reads the
optional enclosing marker. Field and value views inherit the borrow.

A dynamic record or nested field has an erased view. Recover the type
with `meta.project<word>(record.view())?` or `meta.project_mut<word>(view)?`.
A mismatch returns `CommonError.InvalidArgument` before iteration.

`view_mut` requires exclusive access. Mutable fields check ranges, enums,
flags and ownership before changing a value. For plain integer and
floating-point lists, `field.value().as_packed_le()?` borrows the bytes.
`field.set_packed_le(bytes)?` replaces whole elements in one operation.

`meta.create<T, word>(bytes, fill)` initializes a fresh value and calls
`func fill(@borrow_mut view meta.MutableRecordView<word>, data string) Result`.
Failure cleans up partially initialized owners. Structs with defaultable
owning fields get automatic construction and destruction. A custom
lifetime requires both `new` and `destroy`.

For an existing instance, `meta.replace(view, bytes, fill)?` parses into
scratch storage and commits selected fields on success. The standard
`decode_into` functions use this path. Hidden state survives replacement.
Unsupported initialization and readonly writes are rejected. A visitor
may take one extra scalar argument, e.g. `meta.read<word>(value, pack, scale)`
when `pack` declares a matching second parameter.

## Callable and record catalogs

```atl
type Handler func(@borrow_mut ctx Context) Result

@meta.attribute(usage: meta.AttributeUsage.function, signature: Handler)
struct route {
	@meta.unique(group: "http") var path string
	@meta.unique(group: "http") var method Method = Method.get
}

@route(path: "/users", method: Method.post)
@no_heap
func create(@borrow_mut ctx Context) Result => ctx.create_user()
```

The compiler checks parameter types, ownership modes and results when
applying `@route`. A signature is required to call an entry. Import the
handler module explicitly and use `const routes = meta.functions<route>(handlers)`.
Each entry exposes `entry.metadata` and `entry.function`. The selected
public declarations share one uniqueness scope. GET and POST can reuse
a path. A duplicate GET fails. `meta.methods<action>(Store)` selects
unbound methods with an explicit first receiver.

To encapsulate discovery in a library, accept a compile-time module
parameter such as `func register<const SOURCE meta.Module>()`. The caller
imports `handlers` and calls `register<handlers>()`. Inside the function
use `meta.functions<route>(SOURCE)`, once per supported marker.

```atl
import std.attributes as meta
import std.encoding.protobuf as pb
import app.protocol

const packets = meta.records<protocol.packet, pb.protobuf_field>(protocol)
```

A record entry exposes its marker and `entry.record`. Omit the second
type argument for layout information alone. With a writable projection,
`scoped record := pb.decode_dynamic(entry.record, bytes)?` creates a
`DynamicRecord`. Use `record.view()` within the block.

## Code and data

Attributes never change instance layout. The linker retains reachable
tables and handlers. The compiler shares equivalent layouts and uses
relative references to immutable data. Reading metadata needs no startup
registration or heap allocation. Decoding owned values can allocate.

A borrowed input used only through the same projection can share one
implementation across record types, even when the function requests that
view several times. Reading a concrete field or testing type identity
keeps the specializations separate.

Direct `@inline` forwarding
through `read` or `create` avoids a generic codec body per type. A catalog
shares the dispatch path as well. The standard codecs use descriptors.
Handwritten code and external generators can use `std.encoding.json.wire`
and `std.encoding.protobuf.wire` for selected hot messages.

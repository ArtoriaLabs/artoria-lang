# Imported attributes and static metadata

Design target. JSON, Protobuf, binary and INI belong in `std.encoding`.
Third-party packages use the same facilities. The compiler and runtime have
no format names, codec entry points, wire rules or format-specific layouts.

## Declarations

```atl
from std.attributes import (
    attribute, AttributeUsage, field_name, field_type, FieldType, unique,
)

@attribute(usage: AttributeUsage.record)
struct json_serializable {
    var allow_unknown_fields bool = true
}

@attribute(usage: AttributeUsage.field)
struct json_field {
    @unique
    @field_name
    var name string

    @field_type
    var kind FieldType

    var required bool = false
    var omit_empty bool = false
    var quoted bool = false
}
```

Resolve attributes by imported declaration identity. Aliases preserve identity.
Different packages can export the same spelling. Even compiler-recognized
metadata facilities require explicit imports from `std.attributes`. Give them
navigable source declarations with documented signatures, empty bodies where
appropriate and comments identifying compiler behavior. No new global names.

- `AttributeUsage` is a bitflags type. Check targets at compile time.
  `record` covers structs and classes. Other targets include fields, oneofs,
  variants, functions and methods.
- Attribute structs describe immutable metadata. Reject ordinary variables,
  literals and `.new()` for these types. Consumers read immutable views.
- Accept only named arguments. Reject unknown, repeated, mistyped or missing
  required arguments. A property needs a value unless it has a default or
  the compiler supplies it. Omit parentheses when no arguments are needed.
- Allow integers, booleans, floats, static strings, enums and bitflags.
  Evaluate constant expressions with ordinary ATL conversion and overflow
  rules, including imported constants. Reject runtime variables. Fixed-size
  constant arrays remain a possible extension.

```atl
from std.encoding.json import json_serializable, json_field

@json_serializable
struct Player {
    @json_field(
        name: "player_id",
        required: true,
    )
    var id uint64

    @json_field
    @owned var username string

    @json_field(omit_empty: true)
    var level uint32

    var internal_id uint64
}
```

Only explicitly selected members participate. JSON omits `internal_id` in both
directions. There is no `skip` option. `@json_field(required)` and
`@json_field("player_id")` are errors.

## Requested information

- `@field_name` supplies the source name unless the application provides an
  override. Here the effective names are `player_id`, `username` and `level`.
- `@field_type`, `@field_index`, `@type_name`, `@function_name` and `@return_type`
  request compiler facts. Reject attempts to supply those facts as arguments.
  No implicit name strings for consumers that only request numbers or types.
- `FieldType` describes the kind, size, element type, optionality and ownership
  as needed. Preserve nested structure such as `List<Player?>`. Knowing a
  type grants no implicit enumeration of its fields or methods.

## Compile-time constraints

Import `range`, `unique` and `deep_unique` from `std.attributes`. Apply them to
attribute properties. Check effective values after filling defaults and names.

- `@range(min: 1, max: 100)` includes both endpoints.
- `@unique` compares applications of the same attribute among direct siblings
  in one declaration. Separate structs may reuse the same key.
- `@deep_unique` also compares members nested within the same structural
  scope. Embedded groups share the enclosing keys. Independently scoped child
  records start fresh. Check each embedding, even when two fields reuse the
  same group type. Bound recursive traversal and reuse checked summaries.
  The proposed `@deep_unique(through: protobuf_group)` includes keys from
  embedded types marked `@protobuf_group` (including nullable slots). Stop at
  a member with its own key. Other nested types keep independent keys.
  Resolve `through` to an imported or local attribute declaration at compile
  time. It adds no runtime data and is independent of the tuple option `group`.
- Either form accepts `group: "name"`. Properties in one group form a tuple.
  Compare the whole tuple. Each other group and each ungrouped property has
  its own check. Groups are local to their attribute declaration.

For callable catalogs, the explicitly selected declarations form the set
checked for duplicates. Diagnose both conflicting sites. Keep checks bounded
and reusable. Add common static constraints as real use cases arise. No
user validation scripts or startup schema validation pass. Decoders still
validate incoming bytes and values at runtime.

## Signatures and discovery

```atl
from std.attributes import attribute, AttributeUsage, unique

type Handler = func(@borrow_mut ctx HttpContext) Result

@attribute(usage: AttributeUsage.function, signature: Handler)
struct route {
    @unique(group: "http_path")
    var path string

    @unique(group: "http_path")
    var method HttpMethod = HttpMethod.get
}
```

Check the full callable signature, including parameter modes and result, at
the application site. No separate return category or runtime signature check.
GET and POST can share `"/users"`. A second GET conflicts even when one handler
uses the default method.

```atl
import std.attributes
import app.handlers
import app.protocol
from app.http import route, Router
from app.network import packet

const packets = attributes.records<packet>(protocol)

func register_handlers(@borrow_mut router Router) Result {
    for entry in attributes.functions<route>(handlers) {
        options := entry.attribute
        router.register(options.method, options.path, entry.function)?
    }
}
```

Module arguments are compile-time references. A query produces an immutable
catalog of matching declarations in its explicit scope. No program-wide scan,
hidden registration or execution before `main`. Method registration requires
an explicit receiver whose lifetime covers its use. A packet dispatcher can
index IDs to descriptors and share a decoder across the entire catalog.

## Safe access and storage

```atl
func encode_record(@borrow_mut writer Writer, record RecordView) Result {
    for field in record.fields<json_field>() {
        options := field.attribute
        if options.omit_empty && field.is_empty() {
            continue
        }
        writer.write_key(options.name)?
        write_value(writer, field.value())?
    }
}
```

- Bind a borrowed record and its matching descriptor in `RecordView`.
  Field and nested value views inherit that borrow. Never expose unchecked
  offsets, copy owners, box each field or accept a mismatched record.
- `MutableRecordView` requires exclusive access. Writes enforce numeric bounds,
  enum membership, flag masks, optional and oneof state, list initialization
  and ownership transfer. Release replaced owners and respect readonly fields.
- Fresh decode requires valid initialization. Clean up partially decoded owners
  on every failure. Never bypass a custom constructor. Where appropriate,
  `decode_into` updates an explicitly initialized destination. Dynamic dispatch
  requires suitable storage, alignment and cleanup for the selected type.
- Metadata never changes instance size, alignment, ownership, construction,
  destruction or copy rules. Emit only reachable data per type and requested
  attribute. A live function catalog retains its handlers. A JSON query
  alone retains no editor descriptions. Applying an attribute alone roots nothing.
- Store immutable tables in read-only image sections. Share nested descriptors
  and static strings, use relative offsets and pack flags where profitable.
  Physical layout is private. Metadata access needs no heap or startup work.

## Shared codecs

Keep `json.encode(player)` and `json.decode<Player>(data)?` as typed entry
points. Limit type-specific work to storage, views and typed results. Share
the actual codec over descriptors. Avoid instantiating thousands of bodies
before optimization. Measure compiler work as well as emitted code and data.

ATL codecs always use metadata. Expose ordinary stdlib wire primitives for
handwritten codecs and external tools. CCL can emit annotated declarations
by default and direct ATL code for selected hot messages such as an envelope
or position update. Run CCL separately from ATL compilation.

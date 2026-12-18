# Projects

## Imports and initialization

Import files by absolute module path. Parentheses group multiline imports.

```plaintext
import std.testing
import std.collections.map as tables
from root_proj.some_module import Something, Another
from root_proj.another_module import (
    a_func as my_func, // aliasing works
    SomeOtherType,
)
```

- `import` binds a file by its last path component or an explicit alias.
  Use `testing.T` or `tables.Map<int32, string>`. Only exported names are
  accessible. Locals cannot hide the file alias.
- No relative imports or top-level script execution.
- Cyclic imports are allowed. Collect declarations before checking bodies so
  users do not need separate C/C++-style header files.
- Static fields initialize at process startup, not at first use.
- Each file is a compilation unit. Load files breadth-first from the entry, following imports in source order.
  Repeated imports of a file share one set of declarations and globals.
- `import app.net` looks for `net.atl`, then `net/export.atl` if the file
  is absent. A read error or a platform exclusion does not select another file.
  The same rule applies to `from app.net import Client`.
- An optional `export.atl` can define names directly or publish them with
  `from app.net.client export Client`. Normal imports stay local.
- A directory named `internal` is private to its parent directory within
  the same module. Code under `game/render/` can import
  `game.render.internal.tiles`. Code under `game/physics/` can use names
  explicitly re-exported by `game.render`. Aliases follow the same rule.
  A file named `internal.atl` is an ordinary file.
- Every imported name or module alias must be used in the active source,
  except in `export.atl`. An explicit re-export already publishes the name.

## Project manifest and dependencies

Local dependencies use a directory relative to the importing `atl.mod`. The
directory must contain its own `atl.mod`. Quote paths containing spaces.

```plaintext
module app
require ../common
require "./vendor/asset tools" as assets
```

`from assets.images import decode` loads `vendor/asset tools/images.atl`.
An omitted alias defaults to the dependency's declared module name. Aliases
apply only inside the declaring module. The compiler uses `require ../stdlib`
to build against the local `std` module. Other programs can use the bundled
`std` by default. Remote fetching and
version selection remain open.

## Standalone builds

```plaintext
module board
no_std
require ../devices
```

`no_std` in the entry manifest disables the SDK fallback for the whole
dependency graph and omits the target runtime. Explicit local dependencies
still work. A dependency can also use `no_std` to reject implicit SDK imports
in its own files. The compiler supplies process entry, stack probes and
memory operations as needed. A hosted executable still starts at
`func main() int32`. Code requiring runtime services needs its own
implementation. Tests, benchmarks and heap statistics use the hosted runtime.
For a machine without a host OS, select a [freestanding target](../compiler/firmware.md).

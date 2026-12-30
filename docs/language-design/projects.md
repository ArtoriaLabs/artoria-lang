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
- `import app.net` and `from app.net import Client` use either `net.atl` or
  `net/export.atl`. A sibling `net.atl` and `net/` conflict even when the
  directory has no `export.atl` or the file has a platform guard.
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
`std` by default.

Run `atl get github.com/team/library@v1.2.0` to pin a Git commit in
`atl.mod`. Omit the revision for the default branch. Run it again to update
the pin. Local paths and aliases work too, as in
`atl get -C src ../common as shared`. The command looks for the nearest
manifest and recognizes an application's `src/atl.mod` from its root.

```plaintext
#if MODULE_EXISTS(../../library)
require ../../library as shared
#else
require github.com/team/library@v1.2.0 as shared
#endif
```

`MODULE_EXISTS` checks for a local `atl.mod` relative to the declaring
manifest. An invalid local manifest is an error. Only active requirements
are resolved. Git handles HTTPS credentials, SSH and URL rewrites. Keep
credentials out of manifests. The per-user module cache (`ATLMODCACHE`
overrides its location) works offline after the first download. A named
branch or tag keeps its cached snapshot until refreshed with `atl get`.
Use a full commit ID for reproducible deployments.

## Target services

An application can override [platform services](platforms.md) in its manifest.
The SDK remains available on [freestanding targets](../compiler/firmware.md).
Only reachable operations require implementations.

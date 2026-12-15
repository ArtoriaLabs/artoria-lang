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
- `from app.net.client import Client` resolves to `net/client.atl` under the root
  of module `app`. Imported names stay local to the importing file.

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

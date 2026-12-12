# Projects

## Imports and initialization

Import files by absolute module path. Parentheses group multiline imports.

```plaintext
from root_proj.some_module import Something, Another
from root_proj.another_module import (
    a_func as my_func, // aliasing works
    SomeOtherType,
)
```

- No relative imports or top-level script execution.
- Cyclic imports are allowed. Collect declarations before checking bodies so
  users do not need separate C/C++-style header files.
- Static fields initialize at process startup, not at first use.
- Load files breadth-first from the entry, following imports in source order.
  Repeated imports of a file share one set of declarations and globals.
- `from app.net.client import Client` resolves to `net/client.atl` under the root
  of module `app`. Imported names stay local to the importing file.

## Project manifest and dependencies

Local dependencies use a directory relative to the importing `atl.mod`. The
directory must contain its own `atl.mod`. Quote paths containing spaces.

```plaintext
module app
require ../common as common
require "./vendor/asset tools" as assets
```

`from assets.images import decode` loads `vendor/asset tools/images.atl`.
Aliases apply only inside their declaring module. A dependency uses its own
module name for internal imports. `std` is reserved. Remote fetching and
version selection remain open.

# Artoria language design

Artoria (ATL) is a statically typed native language. Compile `.atl`
sources with `atl`. The [executable suites](../tests) exercise the
rules below, including programs the compiler must reject.

## Design priorities

- Keep rebuilds fast and generated code efficient, from interactive game
  development to long-running services and freestanding systems.
- Make ownership, errors and platform dependencies visible. Infer local
  detail when it adds no useful choice for the reader.
- Share algorithms across types and schemas where only the data varies.
  Keep platform code separate so a project can supply its own services.

## Topics

- [Compiler and native builds](compiler/builds.md)
- [Stack safety, recursion and stack reports](compiler/stack.md)
- [External calls and object libraries](compiler/interop.md)
- [Freestanding images](compiler/firmware.md)
- [Optimization levels and SSA inspection](compiler/optimization.md)
- [Intermediate representation and external backends](compiler/backends.md)
- [Declarations, enums, bitflags, generics and nullable values](language-design/syntax.md)
- [Imported attributes, static metadata and discovery](language-design/attributes.md)
- [Tagged unions, pattern matching and switch expressions](language-design/oneof.md)
- [Types, numeric operations and checked casts](language-design/types.md)
- [Ownership, borrowing, moves and returns](language-design/ownership.md)
- [Arrays, slices, lists and strings](language-design/collections.md)
- [Lifetimes, persistent references and allocation](language-design/lifetimes.md)
- [Deferred calls, results and diagnostics](language-design/errors.md)
- [Imports, modules and dependencies](language-design/projects.md)
- [Platform services and startup](language-design/platforms.md)
- [Concurrency and embedded systems](language-design/concurrency.md)
- [System services, databases and networking](language-design/stdlib/system.md)
- [Hashing](language-design/stdlib/hashing.md)

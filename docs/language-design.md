# Artoria language design

These notes include proposals. Use the [executable suites](../tests) for current behavior.

## Purpose

- A strongly typed native language inspired from mature languages/ecosystems.
- Add features for actual project needs. Avoid legacy features and speculative
  generality; improve heavily used features instead.
- Fast development builds and fast generated programs are both priorities.
- Keep algorithms shared when only the data varies. Avoid specializing a
  whole algorithm for each schema, even if the optimizer can merge it later.
- Write less while retaining explicit control. Infer obvious information, such as
  a local's type, and avoid temporary variables or wrappers with no useful purpose.
- Explicitness should expose meaningful choices, not repetitive syntax. Frequently
  used features such as string interpolation must stay concise and readable.
- Separate host and target so new systems can supply their own platform modules.
- Source extension `.atl`, compiler command `atl`.

Intended projects:

| Project | Local source | Motivation |
| --- | --- | --- |
| WGodot | `E:\woto\programming\cpp\wgodot` | Own Godot fork; C++ build times impede iteration, including after gd2cpp improved GDScript execution. |
| freqtrade | `D:\aliwoto\programming\py\crypto\freqtrade` | Rewrite a growing Python codebase in ATL in future; work on `master_strategy.py` stalled despite using NumPy/pandas. |
| Other backends | Various | Use Artoria for everyday project development. |

The WGodot rewrite targets the engine's workloads. Even recent Godot versions
carry legacy systems. Exclude the GDScript VM, ObjectDB, ClassDB, Godot's
reflection system and `get_instance_id()`. Avoid reproducing anti-patterns
such as a file dialog registering itself with an editor pool during
construction. The owning window or dock decides where to attach it.

## Topics

- [Compiler, runtime and native builds](compiler/builds.md)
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
- [Proposed platform services and runtime selection](language-design/platforms.md)
- [Concurrency and embedded systems](language-design/concurrency.md)

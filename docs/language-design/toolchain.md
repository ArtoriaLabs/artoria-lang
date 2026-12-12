# Compiler and runtime

- Go seeds the ATL compiler. Native builds use the Windows x64 calling convention,
  a dedicated instruction encoder, COFF objects and a PE32+ linker.
- Use `@inline` for small, frequently called functions and `@cold` for rare paths.
  The compiler bounds expansion to keep build times predictable.
- Humans and AI agents choose among supported storage/optimization/ownership modes.
  The compiler/analyzer enforces the selected rules across the codebase; annotations
  are not permission to trust unchecked claims. Keep semantic requirements distinct
  from performance hints, whose benefit depends on the workload.
- Go-inspired runtime/library facilities, adapted to native manual memory
  management. No managed execution environment or garbage collector in Artoria
  programs. The bootstrap compiler being written in Go is a separate concern.
- No reflection, runtime field inspection, or type lookup by name. Allow compact
  compiler-generated type identity/compatibility information for checked casts.
  Adapt useful Go library designs using generics and explicit contracts.
- No ClassDB/ObjectDB-style foundation, universal object registry, or automatic
  object IDs. Ordinary objects use native storage and direct typed access.
  Specialized tracking containers require explicit selection for a concrete need.
- Low-level `unsafe` facilities can be introduced when needed.

## Builds and conditional compilation

- Native debug builds include DWARF function and line information.
- Release: strip all application/debug symbols. Retain the compact runtime type
  compatibility records required for checked casts; no reflection metadata.
  The request to leave literally no symbols needs a precise boundary for native
  linking: required imports/exports and execution metadata are separate from
  removable debugging information.
- Use `#ifdef NAME` and `#endif`. Built-in symbols include `WINDOWS`, `AMD64`,
  `TEST` and one of `DEBUG` or `RELEASE`. Add project symbols with `-D NAME`.

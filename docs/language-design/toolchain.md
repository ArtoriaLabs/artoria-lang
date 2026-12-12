# Compiler and runtime

- A previous ATL compiler seeds a self-hosted build. The runtime uses explicit
  ownership. Windows uses system DLLs and Linux uses direct system calls.
  The macOS port calls libSystem through a System V adapter.
- Each build starts from `main`, the entry file's `@test` functions, or the
  runtime exports. Calls, callbacks, cleanup and dynamic dispatch determine
  which bodies and storage are needed. The linker also prunes runtime fragments.
- `check` analyzes the entire imported program, including unused bodies.
- Cache hits require matching compiler, target, runtime, build options, module
  manifests and imported file contents. Tests that observe external state run
  again. Use `test -force` to ignore saved passes.
- Debug builds include DWARF functions and source lines. Release builds keep
  the type information needed for checked casts and strip debugger symbols.
- `likely(condition)` and `unlikely(condition)` guide release code layout.
  Error propagation and failed bounds checks already use cold paths.
  `@cold` groups infrequent functions. `@inline` requests bounded expansion.

## Target selection

Use `#platform linux || macos` on the first line to select an entire file.
Use `#ifdef NAME`, `#ifndef NAME`, `#else` and `#endif` inside files and
manifests. Target symbols include `WINDOWS`, `LINUX`, `MACOS`, `UNIX`, `AMD64`
and `ARM64`. Build symbols include `TEST`, `DEBUG` and `RELEASE`. Use `-D NAME`
for project symbols. Source analysis accepts custom OS names.

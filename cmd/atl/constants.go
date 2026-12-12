package main

const usage = `atl — Artoria bootstrap compiler for Windows x64

  atl check [flags] [file.atl | directory]
  atl build [flags] [-o program.exe] [file.atl | directory]
  atl run   [flags] [file.atl | directory] [-- program arguments]
  atl test  [flags] [-force] [file.atl | directory]
  atl asm   [flags] [file.atl | directory]
  atl bootstrap [-timings] [-o directory] [repository]

Directories use main.atl. Tests prefer *_test.atl files when present.
Flags: -release, -D NAME (repeatable), -timings. Flags precede the input.
`

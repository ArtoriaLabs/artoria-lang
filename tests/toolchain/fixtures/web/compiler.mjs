// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import assert from "node:assert/strict"
import { readFile } from "node:fs/promises"
import { join } from "node:path"
import { pathToFileURL } from "node:url"

const site = process.argv[2]
const { createCompiler } = await import(pathToFileURL(join(site, "compiler.mjs")))
const { instantiate } = await import(pathToFileURL(join(site, "runtime.mjs")))
const module = await WebAssembly.compile(await readFile(join(site, "compiler.wasm")))
const sources = JSON.parse(await readFile(join(site, "stdlib.json"), "utf8"))
const compile = createCompiler(module, sources)

const invalid = await compile("func main() { missing() }")
assert.equal(invalid.status, 1)
assert.match(invalid.diagnostics, /main\.atl:1:/)
assert.equal(invalid.bytes, null)

const source = `from std.memory.layout import size_of
func main() {
	println("ATL ✨", size_of<usize>())
}`
for (const target of ["web-wasm32", "web-wasm64"]) {
	for (const optimization of ["O0", "O1", "O2", "O3", "Os"]) {
		const result = await compile(source, { target, optimization, debug: optimization === "O0", verifyIR: true })
		assert.equal(result.status, 0, result.diagnostics)
		const chunks = []
		const program = await instantiate(result.bytes, {
			output(data) {
				chunks.push(data.slice())
			},
		})
		assert.equal(program.main(), 0)
		assert.equal(Buffer.concat(chunks).toString().trim(), target === "web-wasm32" ? "ATL ✨ 4" : "ATL ✨ 8")
	}
}

const entry = "from game.motion import update\n@export @pure func tick(t int32) int32 => update(t)"
const files = {
	"atl.mod": "module game\n",
	"motion/export.atl": "@pure func update(t int32) int32 => unchecked(t + 1)",
}
const game = await compile(entry, { files, library: true })
assert.equal(game.status, 0, game.diagnostics)
assert.equal((await instantiate(game.bytes)).tick(41), 42)
const isolated = await compile(entry, { library: true })
assert.equal(isolated.status, 1)

// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import assert from "node:assert/strict"
import { readFile } from "node:fs/promises"
import { join } from "node:path"
import { instantiate } from "../../../../scripts/web/runtime.mjs"

const [, , root, target] = process.argv
const wide = target === "web-wasm64"

for (const [name, expected] of [["controller", 37], ["numeric", 0], ["motion", 0], ["standalone", 0]]) {
	const program = await instantiate(await readFile(join(root, name + ".wasm")))
	assert.equal(program.main(), expected, name)
}

const services = await instantiate(await readFile(join(root, "services.wasm")), {
	args: ["ATL 🚀", "", "a b"],
	programPath: "/game/main.wasm",
	env: { GAME: "world 🪐", EMPTY: "" },
})
assert.equal(services.main(), 0)

const library = await readFile(join(root, "library.wasm"))
const api = await instantiate(library, {
	imports: {
		host: {
			mix(...values) {
				assert.deepEqual(values, [-7, 65535, 4.5, 0.5, -4294967295n, -5.75])
				return -3.75
			},
		},
	},
})
assert.equal(api.word_bytes(), wide ? 8n : 4)
assert.equal(api.descriptors(), 1)
assert.equal(api.signed_word(wide ? -2n : -2), -2n)
for (const offset of [0n, 1n, 2n, 3n, 4n, -1n, -(1n << 32n), 1n << 32n, (1n << 32n) + 1n, 1n << 63n]) {
	const sample = Buffer.from("abcd")
	const index = Number(offset)
	assert.equal(api.window(offset), index >= 0 && index <= 2 ? sample.readUInt16LE(index) : 0)
	assert.equal(api.item(offset), sample[index] ?? 0)
}
assert.equal(api.next(wide ? -1n : -1), wide ? 0n : 0)
assert.equal(api.combine(-7, 65535, 4.5, 0.5, -4294967295n, -5.75), 0.75)
assert.equal(api.scale(12.5), 18.75)
assert.equal(api.invert(7), -8)
assert.equal(api.select(true, -1n, 8n), -1n)
assert.equal(api.select(false, -1n, 8n), 8n)

const address = api.pixel()
const pixel = new DataView(api.memory.buffer, Number(address), 4)
pixel.setUint32(0, 0x0033aa66, true)
api.tint(address, 0xff000000)
assert.equal(pixel.getUint32(0, true), 0xff33aa66)

// Keep the reference computation exact across half-word carries, full
// products and division boundaries. Include operations with no legal result.
const unsigned = value => BigInt.asUintN(64, value)
const values = [0n, 1n, 2n, 3n, 1n << 31n, (1n << 32n) - 1n, 1n << 32n, 1n << 63n, unsigned(-1n)]
for (const a of values) {
	for (const b of values) {
		assert.equal(unsigned(api.high(a, b)), (a * b) >> 64n)
		for (const modulus of values) {
			assert.equal(unsigned(api.product_mod(a, b, modulus)), modulus ? a * b % modulus : unsigned(-1n))
		}
	}
	for (let i = 0n; i < 64n; i++) {
		assert.equal(unsigned(api.rotate(a, Number(i))), unsigned(a << i | a >> (64n - i)))
	}
}

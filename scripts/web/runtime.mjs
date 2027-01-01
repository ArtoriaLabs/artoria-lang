// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

export async function instantiate(source, { output, imports = {} } = {}) {
	const host = {
		output(address, length, stderr) {
			const data = new Uint8Array(instance.exports.memory.buffer, Number(address), Number(length))
			output(data, Boolean(stderr))
		},
		clock(wall) {
			return wall ? BigInt(Date.now()) * 1000000n : BigInt(Math.floor(performance.now() * 1000000))
		},
	}
	const module = source instanceof WebAssembly.Module ? source : await WebAssembly.compile(source)
	const instance = await WebAssembly.instantiate(module, { ...imports, atl: { ...host, ...imports.atl } })
	return instance.exports
}

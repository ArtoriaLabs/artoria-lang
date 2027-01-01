// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import { fileImports } from "./files.mjs"
import { threadImports } from "./threads.mjs"

function argumentsBlock(args) {
	if (!args.length) {
		return new Uint8Array()
	}
	const encoder = new TextEncoder()
	const values = args.map(value => encoder.encode(value))
	let offset = (values.length + 1) * 4
	const length = values.reduce((sum, value) => sum + value.length, offset)
	if (length > 0x7fffffff) {
		throw new RangeError("ATL argument list exceeds 2 GiB")
	}
	const bytes = new Uint8Array(length)
	const header = new DataView(bytes.buffer)
	header.setUint32(0, offset, true)
	for (const [index, value] of values.entries()) {
		bytes.set(value, offset)
		offset += value.length
		header.setUint32((index + 1) * 4, offset, true)
	}
	return bytes
}

// JS receives i32 arguments as signed values even for unsigned Wasm offsets.
function position(value) {
	return typeof value === "bigint" ? Number(value) : value >>> 0
}

function fillRandom(data) {
	if (!globalThis.crypto?.getRandomValues) {
		return false
	}
	// Web Crypto limits each call and requires a non-shared view.
	const scratch = data.buffer instanceof ArrayBuffer ? null : new Uint8Array(Math.min(data.length, 65536))
	for (let i = 0; i < data.length; i += 65536) {
		const chunk = data.subarray(i, i + 65536)
		if (scratch) {
			chunk.set(crypto.getRandomValues(scratch.subarray(0, chunk.length)))
		} else {
			crypto.getRandomValues(chunk)
		}
	}
	return true
}

function print(data, stderr) {
	const text = new TextDecoder().decode(data)
	if (stderr) {
		console.error(text)
	} else {
		console.log(text)
	}
}

export async function run(source, options) {
	const pending = []
	const program = await instantiate(source, { ...options, pending })
	try {
		return program.main()
	} finally {
		await Promise.all(pending)
	}
}

export async function instantiate(source, options = {}) {
	const {
		output = print, imports = {}, files = new Map(), args = [],
		env = {}, programPath, thread, pending,
	} = options
	let timer
	let argv
	let values
	function view(address, length) {
		return new Uint8Array(instance.exports.memory.buffer, position(address), position(length))
	}
	// Browser decoders require an unshared buffer. Keep regular modules
	// zero-copy and take a snapshot only at the shared text boundary.
	function textBytes(address, length) {
		const bytes = view(address, length)
		return bytes.buffer instanceof ArrayBuffer ? bytes : bytes.slice()
	}
	const host = {
		...fileImports(files, view, textBytes),
		argument_bytes(address, capacity) {
			argv ??= argumentsBlock(args)
			if (capacity === argv.length && capacity !== 0) {
				view(address, capacity).set(argv)
			}
			return argv.length
		},
		value_bytes(key, length, address, capacity) {
			if (!values) {
				const encoder = new TextEncoder()
				values = new Map()
				for (const [name, value] of Object.entries(env)) {
					if (name) {
						values.set(name, encoder.encode(value))
					}
				}
				if (programPath) {
					values.set("", encoder.encode(programPath))
				}
			}
			const name = new TextDecoder().decode(textBytes(key, length))
			const bytes = values.get(name)
			if (!bytes || bytes.length > 0x7fffffff) {
				return -1
			}
			if (bytes.length && position(capacity) === bytes.length) {
				view(address, capacity).set(bytes)
			}
			return bytes.length
		},
		output(address, length, stderr) {
			output(textBytes(address, length), Boolean(stderr))
		},
		clock(wall) {
			return wall ? BigInt(Date.now()) * 1000000n : BigInt(Math.floor(performance.now() * 1000000))
		},
		sleep(ns) {
			if (typeof SharedArrayBuffer === "undefined" || typeof document !== "undefined") {
				return false
			}
			timer ??= new Int32Array(new SharedArrayBuffer(4))
			Atomics.wait(timer, 0, 0, Number(ns) / 1000000)
			return true
		},
		parallelism() {
			return globalThis.navigator?.hardwareConcurrency ?? 1
		},
		random_bytes(address, length) {
			return fillRandom(view(address, length))
		},
	}
	const module = source instanceof WebAssembly.Module ? source : await WebAssembly.compile(source)
	const threads = await threadImports(module, { thread, args, env, programPath, output, pending })
	const instance = await WebAssembly.instantiate(module, {
		__proto__: null,
		...imports,
		atl: { __proto__: null, ...host, ...threads, ...imports.atl },
	})
	return instance.exports
}

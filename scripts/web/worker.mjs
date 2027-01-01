// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import { loadCompiler } from "./compiler.mjs"
import { instantiate } from "./runtime.mjs"

let compiler

async function run(bytes, args) {
	const start = performance.now()
	const out = new TextDecoder()
	const err = new TextDecoder()
	let stdout = ""
	let stderr = ""
	let size = 0
	const program = await instantiate(bytes, {
		args,
		output(chunk, error) {
			size += chunk.length
			if (size > 1024 * 1024) {
				throw new Error("Playground output exceeded 1 MiB")
			}
			if (error) {
				stderr += err.decode(chunk, { stream: true })
			} else {
				stdout += out.decode(chunk, { stream: true })
			}
		},
	})
	const status = program.main()
	return { status, stdout: stdout + out.decode(), stderr: stderr + err.decode(), runMs: performance.now() - start }
}

self.onmessage = async ({ data }) => {
	try {
		if (data.action === "run") {
			self.postMessage({ result: await run(data.bytes, data.args) })
			return
		}
		compiler ??= loadCompiler()
		const compile = await compiler
		const result = await compile(data.source, data.options)
		self.postMessage({ result }, result.bytes ? [result.bytes.buffer] : [])
	} catch (error) {
		self.postMessage({ error: String(error) })
	}
}

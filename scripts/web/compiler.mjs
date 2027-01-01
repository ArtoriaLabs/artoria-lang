// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import { instantiate } from "./runtime.mjs"

const encoder = new TextEncoder()
const levels = ["O0", "O1", "O2", "O3", "Os"]

async function asset(name) {
	const response = await fetch(new URL(name, import.meta.url))
	if (!response.ok) {
		throw new Error(`ATL ${name} returned HTTP ${response.status}`)
	}
	return response
}

export async function loadCompiler() {
	const [module, sources] = await Promise.all([
		asset("compiler.wasm").then(response =>
			response.headers.get("content-type") === "application/wasm"
				? WebAssembly.compileStreaming(response)
				: response.arrayBuffer().then(bytes => WebAssembly.compile(bytes))
		),
		asset("stdlib.json").then(response => response.json()),
	])
	return createCompiler(module, sources)
}

// Retain the compiled code and read-only SDK bytes across edits. Each build
// owns its allocator, project, diagnostics and output, including after a trap.
export function createCompiler(module, sources) {
	const sdk = new Map()
	for (const [path, source] of Object.entries(sources)) {
		sdk.set("/stdlib/" + path, encoder.encode(source))
	}
	return async function compile(source, {
		target = "web-wasm32", debug = false, optimization = debug ? "O0" : "O1",
		library = false, verifyIR = false, files = {},
	} = {}) {
		if (typeof source !== "string") {
			throw new TypeError("Expected ATL source text")
		}
		if (target !== "web-wasm32" && target !== "web-wasm64") {
			throw new RangeError(`Unknown web target ${target}`)
		}
		const level = levels.indexOf(optimization)
		if (level < 0) {
			throw new RangeError(`Unknown optimization level ${optimization}`)
		}
		const start = performance.now()
		const project = new Map(sdk)
		for (const [path, text] of Object.entries(files)) {
			if (path.split("/").some(part => !part || part === "." || part === "..") || path.includes("\0")) {
				throw new Error(`Expected a project-relative file name, got ${path}`)
			}
			project.set("/project/" + path, encoder.encode(text))
		}
		project.set("/project/main.atl", encoder.encode(source))
		const decoder = new TextDecoder()
		let diagnostics = ""
		const compiler = await instantiate(module, {
			files: project,
			output(bytes) {
				diagnostics += decoder.decode(bytes, { stream: true })
			},
		})
		const status = compiler.compile(target === "web-wasm64", level, debug, library, verifyIR)
		diagnostics += decoder.decode()
		const bytes = status === 0 ? project.get("/project/main.wasm") : null
		return { status, diagnostics, bytes, compileMs: performance.now() - start }
	}
}

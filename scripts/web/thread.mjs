// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

const port = globalThis.process?.versions?.node ? (await import("node:worker_threads")).parentPort : self

function output(bytes, stderr) {
	port.postMessage({ bytes, stderr }, [bytes.buffer])
}

async function execute(thread) {
	const { module, memory, args, env, programPath, entry, context, signal } = thread
	const pending = []
	let status = 2
	try {
		const { instantiate } = await import("./runtime.mjs")
		const program = await instantiate(module, { args, env, programPath, thread, output, pending })
		program.__atl_workers.get(entry)(context, 0n, 0n, 0n)
		status = 1
	} catch (error) {
		output(new TextEncoder().encode(String(error.stack ?? error) + "\n"), true)
	} finally {
		const word = new Int32Array(memory.buffer, signal, 1)
		Atomics.store(word, 0, status)
		Atomics.notify(word, 0)
	}
	await Promise.all(pending)
	port.postMessage(null)
}

if (port.on) {
	port.on("message", execute)
} else {
	port.onmessage = event => execute(event.data)
}

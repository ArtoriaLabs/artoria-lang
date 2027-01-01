// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

let broker

async function workerFactory(thread) {
	if (typeof SharedArrayBuffer === "undefined" || typeof document !== "undefined") {
		return null
	}
	if (!globalThis.Worker && globalThis.process?.versions?.node) {
		const { Worker } = await import("node:worker_threads")
		return () => new Worker(new URL("./thread.mjs", import.meta.url), { type: "module" })
	}
	if (!globalThis.Worker) {
		return null
	}
	if (!thread) {
		broker ??= new Promise((resolve, reject) => {
			const worker = new Worker(new URL("./broker.mjs", import.meta.url), { type: "module" })
			worker.onmessage = ({ data }) => resolve(data)
			worker.onerror = event => reject(new Error(event.message))
		})
	}
	const parent = thread ? self : await broker
	return () => {
		const { port1, port2 } = new MessageChannel()
		parent.postMessage({ spawn: port2 }, [port2])
		return port1
	}
}

// Every worker imports the same memory but gets a private mutable stack
// pointer. The ATL join word is synchronous. JS output is drained after
// the caller returns to the event loop, including output from nested jobs.
export async function threadImports(module, { thread, args, env, programPath, output, pending }) {
	const imports = WebAssembly.Module.imports(module)
	const shared = imports.find(item => item.kind === "memory" && item.module === "atl")
	if (!shared) {
		return {}
	}
	const wide = shared.name === "memory64"
	const memory = thread?.memory ?? new WebAssembly.Memory({
		initial: wide ? 0n : 0,
		maximum: wide ? 262144n : 65536,
		address: wide ? "i64" : "i32",
		shared: true,
	})
	const stack = new WebAssembly.Global({ value: "i64", mutable: true }, thread?.stack ?? 0n)
	const host = { [shared.name]: memory, stack }
	if (!imports.some(item => item.module === "atl" && item.name === "worker_start")) {
		return host
	}

	const newWorker = await workerFactory(thread)
	const pointer = wide ? value => value : value => BigInt(value >>> 0)
	const active = new Map()
	const idle = []
	function create() {
		const worker = newWorker()
		let done
		pending?.push(new Promise(resolve => { done = resolve }))
		const slot = { worker, jobs: 0 }
		function receive(data) {
			if (data) {
				output(data.bytes, data.stderr)
			} else if (--slot.jobs === 0) {
				// No more work was queued during the synchronous Wasm call.
				const index = idle.indexOf(slot)
				if (index >= 0) {
					idle.splice(index, 1)
				}
				if (worker.terminate) {
					worker.terminate()
				} else {
					worker.postMessage(null)
					worker.close()
				}
				done?.()
			}
		}
		if (worker.on) {
			worker.on("message", receive)
		} else {
			worker.onmessage = event => receive(event.data)
		}
		return slot
	}
	host.worker_start = (entry, context, stack, signal) => {
		if (!newWorker) {
			return false
		}
		const slot = idle.pop() ?? create()
		slot.jobs++
		active.set(signal, slot)
		slot.worker.postMessage({
			module, memory, args, env, programPath, entry: Number(pointer(entry)), context: pointer(context),
			stack: pointer(stack), signal: Number(pointer(signal)),
		})
		return true
	}
	host.worker_finish = (signal, status) => {
		const slot = active.get(signal)
		active.delete(signal)
		idle.push(slot)
		if (status !== 1) {
			throw new WebAssembly.RuntimeError("ATL worker trapped")
		}
	}
	return host
}

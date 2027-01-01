// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

// A browser may need the creator's event loop to start a nested Worker.
// Keep creation here so that a synchronous join never blocks startup.
function serve(port) {
	const worker = new Worker(new URL("./thread.mjs", import.meta.url), { type: "module" })
	let job
	port.onmessage = ({ data }) => {
		if (data === null) {
			port.close()
			worker.terminate()
		} else {
			job = data
			worker.postMessage(data)
		}
	}
	worker.onmessage = ({ data }) => {
		if (data?.spawn) {
			serve(data.spawn)
		} else if (data) {
			port.postMessage(data, [data.bytes.buffer])
		} else {
			port.postMessage(null)
		}
	}
	worker.onerror = event => {
		if (job) {
			const word = new Int32Array(job.memory.buffer, job.signal, 1)
			Atomics.store(word, 0, 2)
			Atomics.notify(word, 0)
		}
		port.postMessage({ bytes: new TextEncoder().encode(event.message), stderr: true })
		port.postMessage(null)
	}
}

const { port1, port2 } = new MessageChannel()
port1.onmessage = ({ data }) => serve(data.spawn)
self.postMessage(port2, [port2])

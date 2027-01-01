// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

// One warm compiler per editor. Programs run in disposable workers so an
// infinite loop can be interrupted without fetching the compiler again.
class Task {
	#worker
	#reject

	request(message, timeout) {
		if (this.#reject) {
			this.stop()
		}
		this.#worker ??= new Worker(new URL("./worker.mjs", import.meta.url), { type: "module" })
		let timer
		return new Promise((resolve, reject) => {
			this.#reject = reject
			timer = setTimeout(() => this.stop(new Error(`ATL ${message.action} timed out`)), timeout)
			this.#worker.onerror = event => this.stop(new Error(event.message))
			this.#worker.onmessage = ({ data }) => {
				if (data.error) {
					this.stop(new Error(data.error))
				} else {
					this.#reject = undefined
					if (message.action === "run") {
						this.stop()
					}
					resolve(data.result)
				}
			}
			this.#worker.postMessage(message)
		}).finally(() => clearTimeout(timer))
	}

	stop(reason = new DOMException("Cancelled", "AbortError")) {
		this.#worker?.terminate()
		this.#worker = undefined
		this.#reject?.(reason)
		this.#reject = undefined
	}
}

export class Playground {
	#compiler = new Task()
	#program = new Task()

	compile(source, options = {}) {
		this.#program.stop()
		return this.#compiler.request({ action: "compile", source, options }, options.timeout ?? 30000)
	}

	run(bytes, { args = [], timeout = 3000 } = {}) {
		return this.#program.request({ action: "run", bytes, args }, timeout)
	}

	stop() {
		this.#compiler.stop()
		this.#program.stop()
	}
}

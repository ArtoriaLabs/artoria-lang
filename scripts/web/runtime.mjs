// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

// Optional browser host for modules importing ATL services. Self-contained
// modules can be instantiated with the WebAssembly API directly.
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
		output = print, imports = {}, files, args = [],
		env = {}, programPath, thread, pending, createWorker,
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
	const module = source instanceof WebAssembly.Module ? source : await WebAssembly.compile(source)
	const bindings = WebAssembly.Module.imports(module)
	const host = {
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
	if (files || bindings.some(item => item.module === "atl" && item.kind === "function" && !Object.hasOwn(host, item.name))) {
		Object.assign(host, fileImports(files ?? new Map(), view, textBytes))
	}
	const threads = await threadImports(module, bindings, { thread, args, env, programPath, output, pending, createWorker })
	const instance = await WebAssembly.instantiate(module, {
		__proto__: null,
		...imports,
		atl: { __proto__: null, ...host, ...threads, ...imports.atl },
	})
	return instance.exports
}

let broker

function startWorker(role) {
	const url = new URL(import.meta.url)
	url.searchParams.set("atl-worker", role)
	return new Worker(url, { type: "module" })
}

async function workerFactory(thread) {
	if (typeof SharedArrayBuffer === "undefined" || typeof document !== "undefined") {
		return null
	}
	if (!globalThis.Worker) {
		return null
	}
	if (!thread) {
		broker ??= new Promise((resolve, reject) => {
			const worker = startWorker("broker")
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
async function threadImports(module, imports, { thread, args, env, programPath, output, pending, createWorker }) {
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

	const newWorker = createWorker ?? await workerFactory(thread)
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
				worker.postMessage(null)
				worker.close()
				done?.()
			}
		}
		worker.onmessage = event => receive(event.data)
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

export function serveThread(port, createWorker) {
	port.onmessage = event => {
		if (event.data === null) {
			port.close()
		} else {
			execute(event.data)
		}
	}

	function output(bytes, stderr) {
		port.postMessage({ bytes, stderr }, [bytes.buffer])
	}

	async function execute(thread) {
		const { module, memory, args, env, programPath, entry, context, signal } = thread
		const pending = []
		let status = 2
		try {
			const program = await instantiate(module, { args, env, programPath, thread, output, pending, createWorker })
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
}

// A browser may need the creator's event loop to start a nested Worker.
// Keep creation here so that a synchronous join never blocks startup.
function serve(port) {
	const worker = startWorker("thread")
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

// The same browser module is also the dedicated worker entry point.
// Importing it from another worker must leave that worker's handlers alone.
if (typeof self !== "undefined" && self.location?.href === import.meta.url) {
	const role = new URL(import.meta.url).searchParams.get("atl-worker")
	if (role === "broker") {
		const { port1, port2 } = new MessageChannel()
		port1.onmessage = ({ data }) => serve(data.spawn)
		self.postMessage(port2, [port2])
	} else if (role === "thread") {
		serveThread(self)
	}
}

const encoder = new TextEncoder()
const decoder = new TextDecoder("utf-8", { fatal: true })

function normalize(path) {
	const parts = []
	for (const part of path.split("/")) {
		if (part === "..") {
			parts.pop()
		} else if (part && part !== ".") {
			parts.push(part)
		}
	}
	return "/" + parts.join("/")
}

function parent(path) {
	return path.slice(0, path.lastIndexOf("/")) || "/"
}

// A caller can share immutable source arrays between instances. Direct
// writes replace the whole file. Open descriptions copy on first write.
function fileImports(files, view, textBytes) {
	const dirs = new Set(["/", "/tmp"])
	let nextTemp = 0
	for (const file of files.keys()) {
		for (let dir = parent(file); !dirs.has(dir); dir = parent(dir)) {
			dirs.add(dir)
		}
	}

	function path(address, length) {
		return normalize(decoder.decode(textBytes(address, length)))
	}
	function available(file) {
		return !dirs.has(file) && dirs.has(parent(file)) && !file.includes("\0")
	}
	function children(dir, directories) {
		const prefix = dir === "/" ? dir : dir + "/"
		const names = []
		for (const entry of directories ? dirs : files.keys()) {
			if (entry.startsWith(prefix) && entry.length > prefix.length && !entry.includes("/", prefix.length)) {
				names.push(entry.slice(prefix.length))
			}
		}
		return names
	}

	const handles = openFiles(files, view, path, available)
	return {
		...handles.imports,
		file_size(address, length) {
			return BigInt(files.get(path(address, length))?.length ?? -1)
		},
		read_file(address, length, data, count) {
			const file = path(address, length)
			const bytes = files.get(file)
			if (bytes?.length !== Number(count)) {
				return false
			}
			handles.flush(file)
			view(data, count).set(bytes)
			return true
		},
		write_file(address, length, data, count) {
			const file = path(address, length)
			if (!available(file)) {
				return false
			}
			return handles.replace(file, view(data, count).slice())
		},
		move_file(address, length, destination, count) {
			const from = path(address, length)
			if (!files.has(from)) {
				return false
			}
			const to = count ? path(destination, count) : null
			if (to === from) {
				return true
			}
			if (to && !available(to)) {
				return false
			}
			handles.move(from, to)
			return true
		},
		is_directory(address, length) {
			return dirs.has(path(address, length))
		},
		make_directory(address, length) {
			const dir = path(address, length)
			if (dirs.has(dir) || files.has(dir)) {
				return 1
			}
			if (!dirs.has(parent(dir)) || dir.includes("\0")) {
				return -1
			}
			dirs.add(dir)
			return 0
		},
		remove_directory(address, length) {
			const dir = path(address, length)
			if (dir === "/" || children(dir, true).length || children(dir, false).length) {
				return false
			}
			return dirs.delete(dir)
		},
		reserve_temp(address, length) {
			const dir = path(address, length)
			if (!dirs.has(dir)) {
				return -1n
			}
			let file
			do {
				file = normalize(dir + "/.atl-" + ++nextTemp)
			} while (files.has(file) || dirs.has(file))
			files.set(file, new Uint8Array())
			return BigInt(nextTemp)
		},
		list_directory(address, length, directories, data, capacity) {
			const dir = path(address, length)
			if (!dirs.has(dir)) {
				return -1n
			}
			const bytes = encoder.encode(children(dir, directories).join("\0"))
			if (Number(capacity) >= bytes.length) {
				view(data, capacity).set(bytes)
			}
			return BigInt(bytes.length)
		},
	}
}

// File descriptions survive rename and unlink. Region locks are owned
// by a description, while shared mappings live until their last release.
function lock(file, handle, start, end, exclusive, release) {
	const retained = []
	for (const prior of file.locks) {
		if (prior.end <= start || prior.start >= end) {
			retained.push(prior)
		} else if (prior.handle !== handle) {
			if (!release && (exclusive || prior.exclusive)) {
				return false
			}
			retained.push(prior)
		} else {
			if (prior.start < start) {
				retained.push({ ...prior, end: start })
			}
			if (prior.end > end) {
				retained.push({ ...prior, start: end })
			}
		}
	}
	if (!release) {
		retained.push({ handle, start, end, exclusive })
	}
	file.locks = retained
	return true
}

function timestamp() {
	return BigInt(Date.now()) * 1000000n
}

function openFiles(files, view, path, available) {
	const nodes = new Map()
	const handles = new Map()
	const mappings = new Map()
	let next = 1n

	function install(file, data) {
		file.data = data
		file.owned = true
		if (file.name !== null) {
			files.set(file.name, data)
		}
	}

	function own(file) {
		if (!file.owned) {
			install(file, new Uint8Array(file.data))
		}
	}

	function flush(file) {
		if (file.mapping) {
			file.data.set(view(file.mapping.address, file.mapping.size))
		}
	}

	function refresh(file) {
		file.modified = timestamp()
		if (file.mapping) {
			const { address, size } = file.mapping
			view(address, size).set(file.data.subarray(0, size))
		}
	}

	function resize(file, length) {
		if (length < (file.mapping?.size ?? 0)) {
			return false
		}
		try {
			const data = new Uint8Array(length)
			flush(file)
			data.set(file.data.subarray(0, length))
			install(file, data)
			file.modified = timestamp()
			return true
		} catch (error) {
			if (error instanceof RangeError) {
				return false
			}
			throw error
		}
	}

	return {
		flush(name) {
			const file = nodes.get(name)
			if (file) {
				flush(file)
			}
		},
		replace(name, data) {
			const file = nodes.get(name)
			if (!file) {
				files.set(name, data)
			} else {
				if (file.mapping && data.length < file.mapping.size) {
					return false
				}
				install(file, data)
				refresh(file)
			}
			return true
		},
		move(from, to) {
			if (to !== null) {
				const previous = nodes.get(to)
				if (previous) {
					previous.name = null
					nodes.delete(to)
				}
				files.set(to, files.get(from))
			}
			const file = nodes.get(from)
			if (file) {
				file.name = to
				nodes.delete(from)
				if (to !== null) {
					nodes.set(to, file)
				}
			}
			files.delete(from)
		},
		imports: {
			open_file(address, length, writable, create, exclusive) {
				const name = path(address, length)
				if (!available(name)) {
					return -1n
				}
				if (files.has(name)) {
					if (exclusive) {
						return -2n
					}
				} else if (create) {
					files.set(name, new Uint8Array())
				} else {
					return -1n
				}
				let file = nodes.get(name)
				if (!file) {
					file = { name, data: files.get(name), owned: false, locks: [], modified: timestamp() }
					nodes.set(name, file)
				}
				const handle = next++
				handles.set(handle, { file, writable })
				return handle
			},
			close_file(handle) {
				const description = handles.get(handle)
				if (!description) {
					return false
				}
				const { file } = description
				file.locks = file.locks.filter(item => item.handle !== handle)
				return handles.delete(handle)
			},
			same_file(handle, address, length) {
				return handles.get(handle).file.name === path(address, length)
			},
			handle_size(handle) {
				return BigInt(handles.get(handle).file.data.length)
			},
			modified(handle) {
				return handles.get(handle).file.modified
			},
			touch_file(handle, stamp) {
				const { file, writable } = handles.get(handle)
				if (writable) {
					file.modified = stamp
				}
				return writable
			},
			resize_file(handle, size) {
				const { file, writable } = handles.get(handle)
				return writable && resize(file, Number(size))
			},
			read_at(handle, offset, address, length) {
				const { file } = handles.get(handle)
				flush(file)
				const start = Number(offset)
				const data = file.data.subarray(start, start + Number(length))
				view(address, length).set(data)
				return BigInt(data.length)
			},
			write_at(handle, offset, address, length) {
				const { file, writable } = handles.get(handle)
				if (!writable) {
					return -1n
				}
				const end = Number(offset) + Number(length)
				if (end > file.data.length && !resize(file, end)) {
					return -2n
				}
				own(file)
				flush(file)
				file.data.set(view(address, length), Number(offset))
				refresh(file)
				return BigInt(length)
			},
			lock_file(handle, offset, length, exclusive, release) {
				const { file, writable } = handles.get(handle)
				if (exclusive && !writable) {
					return -1
				}
				return lock(file, handle, offset, offset + length, exclusive, release) ? 0 : 1
			},
			sync_file(handle) {
				flush(handles.get(handle).file)
			},
			// A first call without storage looks up an existing mapping.
			// On a miss ATL reserves a block with its own allocator.
			map_file(handle, length, write, storage) {
				const { file, writable } = handles.get(handle)
				if (write && !writable) {
					return -1n
				}
				if (!file.mapping) {
					if (!storage) {
						return 0n
					}
					own(file)
					const address = typeof storage === "bigint" ? storage : BigInt(storage >>> 0)
					const size = file.data.length
					view(address, size).set(file.data)
					file.mapping = { address, size, uses: 0 }
					mappings.set(address, file)
				}
				if (length > file.mapping.size) {
					return -2n
				}
				file.mapping.uses++
				return file.mapping.address
			},
			unmap_file(address) {
				const file = mappings.get(address)
				if (!file) {
					return -1
				}
				flush(file)
				if (--file.mapping.uses !== 0) {
					return 0
				}
				mappings.delete(address)
				file.mapping = undefined
				return 1
			},
		},
	}
}

// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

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

// Each instance gets an isolated filesystem. Hosts can supply an immutable
// SDK by sharing its byte arrays. Writes always replace the complete file.
export function fileImports(files, view) {
	const dirs = new Set(["/"])
	let nextTemp = 0
	function directory(path) {
		if (dirs.has(path)) {
			return
		}
		dirs.add(path)
		directory(path.slice(0, path.lastIndexOf("/")) || "/")
	}
	for (const file of files.keys()) {
		directory(file.slice(0, file.lastIndexOf("/")) || "/")
	}
	function path(address, length) {
		return normalize(decoder.decode(view(address, length)))
	}
	return {
		file_size(address, length) {
			return BigInt(files.get(path(address, length))?.length ?? -1)
		},
		read_file(address, length, data, count) {
			const bytes = files.get(path(address, length))
			if (bytes?.length !== Number(count)) {
				return false
			}
			view(data, count).set(bytes)
			return true
		},
		write_file(address, length, data, count) {
			const file = path(address, length)
			if (dirs.has(file) || !dirs.has(file.slice(0, file.lastIndexOf("/")) || "/")) {
				return false
			}
			files.set(file, view(data, count).slice())
			return true
		},
		move_file(address, length, destination, count) {
			const from = path(address, length)
			if (!files.has(from)) {
				return false
			}
			if (count) {
				const to = path(destination, count)
				if (to === from) {
					return true
				}
				files.set(to, files.get(from))
			}
			return files.delete(from)
		},
		directory_op(address, length, create) {
			const dir = path(address, length)
			if (create && !files.has(dir)) {
				directory(dir)
			}
			return dirs.has(dir)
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
			const prefix = dir === "/" ? dir : dir + "/"
			const names = []
			for (const entry of directories ? dirs : files.keys()) {
				if (entry.startsWith(prefix) && entry.length > prefix.length && !entry.includes("/", prefix.length)) {
					names.push(entry.slice(prefix.length))
				}
			}
			const bytes = encoder.encode(names.join("\0"))
			if (Number(capacity) >= bytes.length) {
				view(data, capacity).set(bytes)
			}
			return BigInt(bytes.length)
		},
	}
}

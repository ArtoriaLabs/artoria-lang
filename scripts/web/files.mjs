// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import { openFiles } from "./handles.mjs"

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
export function fileImports(files, view, textBytes) {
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

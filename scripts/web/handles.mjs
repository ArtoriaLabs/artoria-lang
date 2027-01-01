// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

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

export function openFiles(files, view, path, available) {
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

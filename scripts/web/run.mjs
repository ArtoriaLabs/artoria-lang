// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import { readFile } from "node:fs/promises"
import { run } from "./runtime.mjs"

process.exitCode = await run(await readFile(process.argv[2]), {
	args: process.argv.slice(3),
	output(data, stderr) {
		const stream = stderr ? process.stderr : process.stdout
		stream.write(Buffer.from(data))
	},
})

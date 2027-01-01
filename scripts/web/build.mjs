// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import { execFileSync } from "node:child_process"
import { copyFile, mkdir, readdir, readFile, writeFile } from "node:fs/promises"
import { join, resolve } from "node:path"
import { fileURLToPath } from "node:url"

const here = fileURLToPath(new URL(".", import.meta.url))
const root = resolve(here, "../..")
const destination = resolve(process.argv[2] ?? join(root, ".local-tmp/web"))
const compiler = process.argv[3] ?? "atl"
const target = process.argv[4] ?? "web-wasm32"
if (target !== "web-wasm32" && target !== "web-wasm64") {
	throw new RangeError("Expected web-wasm32 or web-wasm64 as the compiler target")
}
const stdlib = join(root, "src/stdlib")

await mkdir(destination, { recursive: true })
execFileSync(compiler, [
	"build", "-lib", "-target", target, "-O2", "-verify-ir",
	"-o", join(destination, "compiler.wasm"), join(root, "src/compiler/web.atl"), stdlib,
], { stdio: "inherit", windowsHide: true })

const sources = {}
const paths = await readdir(stdlib, { recursive: true })
for (const path of paths.sort()) {
	if (path.endsWith(".atl") || path === "atl.mod") {
		sources[path.replaceAll("\\", "/")] = await readFile(join(stdlib, path), "utf8")
	}
}
await writeFile(join(destination, "stdlib.json"), JSON.stringify(sources))
for (const path of ["runtime.mjs", "threads.mjs", "thread.mjs", "broker.mjs", "files.mjs", "handles.mjs", "compiler.mjs", "worker.mjs", "playground.mjs", "editor.mjs", "index.html"]) {
	await copyFile(join(here, path), join(destination, path))
}
console.log(`Built ATL playground at ${destination}`)

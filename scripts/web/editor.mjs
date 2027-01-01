// Artoria (ATL) - Copyright (c) 2026 ArtoriaLabs
// SPDX-License-Identifier: MIT

import { Playground } from "./playground.mjs"

const template = document.createElement("template")
template.innerHTML = `
<style>
:host {
	display: block;
	background: #101c27;
	color: #ecf1f4;
	border-radius: 12px;
	overflow: hidden;
	font: 14px/1.6 system-ui, sans-serif;
	color-scheme: dark;
}
nav, footer { display: flex; align-items: center; gap: 12px; padding: 10px 16px }
nav { background: #1c303d }
strong { margin-right: auto }
button, select { font: inherit; cursor: pointer; border-radius: 6px; padding: 3px 10px }
button { background: #8ce4c0; color: #101c27; border: 1px solid transparent; font-weight: 600 }
select { color: inherit; background: inherit; border: 1px solid #617484 }
textarea, pre {
	box-sizing: border-box;
	width: 100%;
	font: 15px/1.65 ui-monospace, Consolas, monospace;
	tab-size: 4;
	padding: 16px 20px;
	margin: 0;
}
textarea { display: block; color: inherit; color-scheme: dark; background: transparent; border: 0; resize: vertical }
textarea:focus-visible { outline: 2px solid #8ce4c0; outline-offset: -2px }
pre { min-height: 5em; max-height: 24em; overflow: auto; background: #0b141d; white-space: pre-wrap; overflow-wrap: anywhere }
pre[data-error] { color: #ffa598 }
footer { color: #b3c7d6; font-size: 12px; justify-content: space-between }
</style>
<nav>
	<strong>main.atl</strong>
	<select aria-label="Target"><option>web-wasm32</option><option>web-wasm64</option></select>
	<select aria-label="Optimization"><option>O0</option><option selected>O1</option><option>O2</option><option>O3</option><option>Os</option></select>
	<button type="button">Run</button>
</nav>
<textarea aria-label="ATL code" spellcheck="false" autocorrect="off" autocapitalize="off" wrap="off"></textarea>
<pre aria-label="Output" aria-live="polite"></pre>
<footer>
	<label><input type="checkbox" checked> Run on edit</label>
	<span role="status"></span>
</footer>
`

export class AtlPlayground extends HTMLElement {
	#playground = new Playground()
	#timer
	#revision = 0
	#busy = false
	#editor
	#output
	#status
	#button
	#automatic

	constructor() {
		super()
		const root = this.attachShadow({ mode: "open" })
		root.append(template.content.cloneNode(true))
		this.#editor = root.querySelector("textarea")
		this.#output = root.querySelector("pre")
		this.#status = root.querySelector("span")
		this.#button = root.querySelector("button")
		this.#automatic = root.querySelector("input")
		this.#button.onclick = () => this.#busy ? this.stop() : this.run()
		this.#editor.onkeydown = event => {
			if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
				event.preventDefault()
				this.run()
			}
		}
		root.addEventListener("input", () => {
			clearTimeout(this.#timer)
			if (this.#automatic.checked) {
				this.#timer = setTimeout(() => this.run(), 350)
			}
		})
	}

	connectedCallback() {
		if (!this.#editor.value) {
			this.#editor.value = this.textContent.trim()
			this.#editor.rows = Math.max(6, this.#editor.value.split("\n").length + 1)
		}
		this.#status.textContent = "Ctrl + Enter to run"
	}

	disconnectedCallback() {
		this.stop()
	}

	stop() {
		clearTimeout(this.#timer)
		this.#revision++
		this.#playground.stop()
		this.#busy = false
		this.#button.textContent = "Run"
		this.#status.textContent = "Stopped"
	}

	async run() {
		clearTimeout(this.#timer)
		const revision = ++this.#revision
		this.#busy = true
		this.#button.textContent = "Stop"
		this.#status.textContent = "Compiling…"
		const [target, optimization] = this.shadowRoot.querySelectorAll("select")
		try {
			const build = await this.#playground.compile(this.#editor.value, {
				target: target.value, optimization: optimization.value,
			})
			if (revision !== this.#revision) {
				return
			}
			const timing = `Compiled in ${build.compileMs.toFixed(1)} ms`
			if (build.status) {
				this.#output.textContent = build.diagnostics
				this.#output.toggleAttribute("data-error", true)
				this.#status.textContent = "Compilation failed"
				return
			}
			this.#status.textContent = "Running…"
			const execution = await this.#playground.run(build.bytes)
			if (revision !== this.#revision) {
				return
			}
			this.#output.textContent = execution.stdout + execution.stderr
			this.#output.toggleAttribute("data-error", execution.status !== 0)
			this.#status.textContent = `${timing} · Ran in ${execution.runMs.toFixed(1)} ms · Exit ${execution.status}`
		} catch (error) {
			if (revision === this.#revision) {
				this.#output.textContent = error.message
				this.#output.toggleAttribute("data-error", true)
				this.#status.textContent = "Failed"
			}
		} finally {
			if (revision === this.#revision) {
				this.#busy = false
				this.#button.textContent = "Run"
			}
		}
	}
}

customElements.define("atl-playground", AtlPlayground)

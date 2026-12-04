// The display core in the browser (spec 12 §2): the firmware's C++ drawing code compiled to
// WebAssembly (firmware/lib/KickerDisplay/tools/build-wasm.sh), so the simulator and the display
// lab show what a real screen shows, pixel for pixel.

type Exports = {
	memory: WebAssembly.Memory;
	_initialize(): void;
	kd_in(): number;
	kd_in_size(): number;
	kd_out(): number;
	kd_new(w: number, h: number, mono: number): number;
	kd_free(s: number): void;
	kd_config(s: number, len: number): number;
	kd_state(s: number, len: number, now: number): number;
	kd_anim(s: number, len: number, now: number, variant: number): number;
	kd_anim_pick(s: number, len: number, now: number, pick: number): number;
	kd_animating(s: number, now: number): number;
	kd_connected(s: number, connected: number, now: number): void;
	kd_asleep(s: number, asleep: number, now: number): void;
	kd_seed(s: number, seed: number): void;
	kd_text_fits(s: number, len: number): number;
	kd_render(s: number, now: number): number;
	kd_anim_count(): number;
	kd_anim_name(i: number): number;
	kd_anim_variants(len: number): number;
	kd_anim_duration(len: number, variant: number): number;
};

const encoder = new TextEncoder();
const decoder = new TextDecoder();

/** The core's time: milliseconds, wrapping like millis() on the board. */
export const now = () => Math.floor(performance.now()) >>> 0;

export class Core {
	#x: Exports;
	constructor(x: Exports) {
		this.#x = x;
	}

	/** Puts a string into the core's input buffer; returns its length in bytes. */
	put(s: string): number {
		const bytes = encoder.encode(s);
		const size = this.#x.kd_in_size();
		if (bytes.length > size) throw new Error('display core: input too long');
		new Uint8Array(this.#x.memory.buffer, this.#x.kd_in(), bytes.length).set(bytes);
		return bytes.length;
	}

	get x() {
		return this.#x;
	}

	/** The animations the core plays, with their variants and lengths. */
	animations(): { name: string; variants: number; ms: number[] }[] {
		const out = [];
		for (let i = 0; i < this.#x.kd_anim_count(); i++) {
			const len = this.#x.kd_anim_name(i);
			const name = decoder.decode(new Uint8Array(this.#x.memory.buffer, this.#x.kd_out(), len));
			const variants = this.#x.kd_anim_variants(this.put(name));
			const ms = [];
			for (let v = 0; v < variants; v++) ms.push(this.#x.kd_anim_duration(this.put(name), v));
			out.push({ name, variants, ms });
		}
		return out;
	}

	screen(w: number, h: number, mono: boolean): Screen {
		const p = this.#x.kd_new(w, h, mono ? 1 : 0);
		if (!p) throw new Error(`display core: no screen ${w}×${h}`);
		return new Screen(this, p, w, h);
	}
}

/** One display: what it was sent, drawn on request. */
export class Screen {
	#core: Core;
	#p: number;
	readonly w: number;
	readonly h: number;

	constructor(core: Core, p: number, w: number, h: number) {
		this.#core = core;
		this.#p = p;
		this.w = w;
		this.h = h;
	}

	config(cfg: unknown) {
		this.#core.x.kd_config(this.#p, this.#core.put(JSON.stringify(cfg)));
	}
	state(st: unknown, at = now()) {
		this.#core.x.kd_state(this.#p, this.#core.put(JSON.stringify(st)), at);
	}
	/** variant -1 = picked at random, like a real display; false = an unknown name. */
	anim(name: string, at = now(), variant = -1): boolean {
		return this.#core.x.kd_anim(this.#p, this.#core.put(name), at, variant) === 1;
	}
	/** An anim command with a pick: the same variant as every display that gets the same pick. */
	animPick(name: string, pick: number, at = now()): boolean {
		return this.#core.x.kd_anim_pick(this.#p, this.#core.put(name), at, pick >>> 0) === 1;
	}
	animating(at = now()) {
		return this.#core.x.kd_animating(this.#p, at) === 1;
	}
	connected(c: boolean, at = now()) {
		this.#core.x.kd_connected(this.#p, c ? 1 : 0, at);
	}
	asleep(a: boolean, at = now()) {
		this.#core.x.kd_asleep(this.#p, a ? 1 : 0, at);
	}
	seed(s: number) {
		this.#core.x.kd_seed(this.#p, s >>> 0);
	}
	/** Whether a message text shows in full on this screen with its look. */
	textFits(s: string) {
		return this.#core.x.kd_text_fits(this.#p, this.#core.put(s)) === 1;
	}
	/** Draws the frame for `at` into img (w × h). */
	render(img: ImageData, at = now()) {
		const p = this.#core.x.kd_render(this.#p, at);
		img.data.set(new Uint8ClampedArray(this.#core.x.memory.buffer, p, this.w * this.h * 4));
	}
	free() {
		if (this.#p) this.#core.x.kd_free(this.#p);
		this.#p = 0;
	}
}

let loading: Promise<Core> | null = null;

/** Loads the core once per page. */
export function loadCore(): Promise<Core> {
	loading ??= (async () => {
		const res = await fetch('/display/kicker-display.wasm');
		if (!res.ok) throw new Error(`display core: ${res.status}`);
		let memory: WebAssembly.Memory | null = null;
		// the few WASI calls the C library may make: printing goes nowhere
		const wasi = {
			fd_write: (_fd: number, iovs: number, n: number, written: number) => {
				const v = new DataView(memory!.buffer);
				let total = 0;
				for (let i = 0; i < n; i++) total += v.getUint32(iovs + i * 8 + 4, true);
				v.setUint32(written, total, true);
				return 0;
			},
			fd_close: () => 0,
			fd_seek: () => 0,
			proc_exit: () => {
				throw new Error('display core: exit');
			}
		};
		const { instance } = await WebAssembly.instantiate(await res.arrayBuffer(), { wasi_snapshot_preview1: wasi });
		const x = instance.exports as unknown as Exports;
		memory = x.memory;
		x._initialize();
		return new Core(x);
	})();
	loading.catch(() => (loading = null));
	return loading;
}

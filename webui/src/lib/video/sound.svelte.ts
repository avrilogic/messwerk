// Plays the sound of a device. An <audio> would collect half a minute first,
// and an AudioWorklet needs HTTPS, so the pieces are lined up here.
const rate = 48_000;
/** Seconds between the sound and its arrival; more is late, less stutters. */
const ahead = 0.15;

export class Listener {
	on = $state(false);
	#end?: AbortController;

	/** Call it from a click: browsers allow sound only then. */
	async start(device: string, failed: () => void) {
		this.stop();
		const end = (this.#end = new AbortController());
		this.on = true;
		const out = new AudioContext({ sampleRate: rate, latencyHint: 'interactive' });
		try {
			const res = await fetch(`/media/sound/${encodeURIComponent(device)}`, { signal: end.signal });
			if (!res.ok || !res.body) throw new Error(`no sound: ${res.status}`);
			const reader = res.body.getReader();
			let rest = new Uint8Array();
			let next = 0;
			for (;;) {
				const { done, value } = await reader.read();
				if (done) throw new Error('the sound ended');
				const all = new Uint8Array(rest.length + value.length);
				all.set(rest);
				all.set(value, rest.length);
				const frames = Math.floor(all.length / 4);
				rest = all.slice(frames * 4);
				// After a pause: begin again. Too far behind: leave something out.
				if (next < out.currentTime) next = out.currentTime + ahead;
				if (!frames || next > out.currentTime + 4 * ahead) continue;
				const view = new DataView(all.buffer, 0, frames * 4);
				const piece = out.createBuffer(2, frames, rate);
				for (const side of [0, 1]) {
					const to = piece.getChannelData(side);
					for (let i = 0; i < frames; i++) to[i] = view.getInt16(4 * i + 2 * side, true) / 32768;
				}
				const source = out.createBufferSource();
				source.buffer = piece;
				source.connect(out.destination);
				source.start(next);
				next += frames / rate;
			}
		} catch {
			if (!end.signal.aborted) failed();
		} finally {
			void out.close();
			if (this.#end === end) this.stop();
		}
	}

	stop() {
		this.#end?.abort();
		this.#end = undefined;
		this.on = false;
	}
}

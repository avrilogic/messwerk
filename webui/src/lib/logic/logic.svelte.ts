import { clone, equals } from '@bufbuild/protobuf';
import { analyzers, errorText } from '../api.js';
import { follow } from '../follow.js';
import { DeviceState } from '../gen/messwerk/v1/device_pb.js';
import { LogicDoing, LogicSettingsSchema, type LogicCapture, type LogicMessage, type LogicSettings } from '../gen/messwerk/v1/logic_pb.js';
import type { Decoder } from './decoder.svelte.js';
import { toLevels, within, type Part, type Waves } from './logic.js';

/** The logic analyzer as this page sees it. */
export class LogicView {
	ready = $state(false);
	/** Why there is nothing to see; empty while everything works. */
	problem = $state('Connecting…');
	doing = $state(LogicDoing.NOTHING);
	/** How much of the running capture is there, from 0 to 1. */
	taken = $state(0);
	failure = $state('');
	/** What the next capture will be; it counts when it starts. */
	settings = $state.raw<LogicSettings>();
	capture = $state.raw<LogicCapture>();
	rates = $state.raw<number[]>([]);
	mostSamples = $state(1);
	/** What is on the screen. */
	part = $state.raw<Part>({ from: 0, to: 1 });

	#theirs?: LogicSettings;

	/** Follows the instrument; returns a function that ends it. */
	follow() {
		return follow({
			open: (signal) => analyzers.watchLogic({}, { signal }),
			connected: (ok, err) => {
				if (ok) return;
				this.ready = false;
				this.problem = errorText(err);
			},
			got: (m) => {
				this.ready = m.state === DeviceState.READY;
				this.problem = m.problem;
				this.doing = m.doing;
				this.taken = m.taken;
				this.failure = m.failure;
				if (m.rates.length) [this.rates, this.mostSamples] = [m.rates, m.mostSamples];
				// Somebody started a capture: go on from its settings. Otherwise what
				// was changed here stays.
				if (m.settings && !(this.#theirs && equals(LogicSettingsSchema, this.#theirs, m.settings))) {
					this.settings = this.#theirs = m.settings;
				}
				if (m.capture && m.capture.number !== this.capture?.number) {
					this.capture = m.capture;
					this.part = { from: 0, to: m.capture.samples };
				}
			}
		});
	}

	change(how: (s: LogicSettings) => void) {
		if (!this.settings) return;
		const s = clone(LogicSettingsSchema, this.settings);
		how(s);
		// What the instrument can do: every second byte halves the speed, and the
		// memory has an end.
		if (s.channels > 0xff) s.rate = Math.min(s.rate, 12e6);
		const longest = Math.floor((this.mostSamples / s.rate) * 1e6);
		if (Number(s.lengthUs) > longest) s.lengthUs = BigInt(longest);
		this.settings = s;
	}

	async toggle() {
		if (this.doing === LogicDoing.NOTHING) await analyzers.captureLogic({ settings: this.settings });
		else await analyzers.stopLogic({});
	}

	show(p: Part) {
		if (this.capture) this.part = within(p, this.capture.samples);
	}
	fit() {
		if (this.capture) this.part = { from: 0, to: this.capture.samples };
	}
}

/** The curves for what is on the screen, and some more on both sides. */
export class WaveLoader {
	waves = $state.raw<Waves>();
	#number = 0;
	#busy = false;
	#next?: () => Promise<void>;

	load(c: LogicCapture, p: Part, width: number) {
		if (this.#number !== c.number) [this.#number, this.waves] = [c.number, undefined];
		const size = p.to - p.from;
		const { from, to } = within({ from: Math.floor(p.from - size), to: Math.ceil(p.to + size) }, c.samples);
		const columns = Math.min(4096, Math.max(1, Math.round((width * (to - from)) / size)));
		const have = this.waves;
		// Good enough: it covers the screen, as finely as the screen is.
		if (have && have.from <= p.from && have.to >= p.to) {
			const fine = (have.to - have.from) / have.low.length;
			if (fine <= Math.max((size / width) * 1.3, 1) && fine >= size / width / 3) return;
		}
		this.#next = async () => {
			const r = await analyzers.getLogicWaves({ capture: c.number, from: Math.floor(from), to: Math.ceil(to), columns });
			if (this.#number === c.number) this.waves = { from: Math.floor(from), to: Math.ceil(to), low: toLevels(r.low), high: toLevels(r.high) };
		};
		void this.#run();
	}
	// One question at a time; of those that come meanwhile only the last one counts.
	async #run() {
		if (this.#busy) return;
		this.#busy = true;
		while (this.#next) {
			const ask = this.#next;
			this.#next = undefined;
			// A newer capture has replaced this one: its curves are on their way.
			await ask().catch(() => {});
		}
		this.#busy = false;
	}
}

/** What a decoder found in a capture. */
export class Decoding {
	messages = $state.raw<LogicMessage[]>([]);
	baud = $state(0);
	more = $state(false);
	/** Why there is nothing. */
	problem = $state('');
	#asked = 0;

	async load(number: number | undefined, request: Decoder['request']) {
		const asked = ++this.#asked;
		const set = (messages: LogicMessage[], baud = 0, more = false, problem = '') => {
			if (asked === this.#asked) [this.messages, this.baud, this.more, this.problem] = [messages, baud, more, problem];
		};
		if (!number || !request) return set([]);
		try {
			const r = await analyzers.getLogicDecoding({ capture: number, ...request });
			set(r.messages, r.baud, r.more, r.messages.length ? '' : 'Nothing found with these settings.');
		} catch (err) {
			set([], 0, false, errorText(err));
		}
	}
}

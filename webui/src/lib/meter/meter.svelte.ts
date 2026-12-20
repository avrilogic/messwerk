import { errorText, meters } from '../api.js';
import { follow } from '../follow.js';
import { DeviceState } from '../gen/messwerk/v1/device_pb.js';
import { MeterFunction, type MeterMode, type MeterReading, type Recording } from '../gen/messwerk/v1/meter_pb.js';
import { toPoints, type Point } from './meter.js';

/** Ten minutes at two readings a second, like the server; more with a longer interval. */
const most = 1200;

interface Extremes {
	min: number;
	max: number;
	sum: number;
	count: number;
	since: number;
}

/** The multimeter as this page sees it. */
export class MeterView {
	ready = $state(false);
	/** Why there is nothing to see; empty while everything works. */
	problem = $state('Connecting…');
	reading = $state.raw<MeterReading>();
	modes = $state.raw<MeterMode[]>([]);
	recording = $state.raw<Recording>();
	/** Seconds between two points; 0: every reading. */
	interval = $state(0);
	intervals = $state.raw<number[]>([]);
	points = $state.raw<Point[]>([]);
	/** Of every reading since the page was opened or they were reset, also of those between two points. */
	extremes = $state.raw<Extremes>();

	#function = MeterFunction.UNSPECIFIED;
	/** When the last reading was taken that counts in `extremes`. */
	#counted = -Infinity;

	/** Follows the instrument; returns a function that ends it. */
	follow() {
		return follow({
			open: (signal) => meters.watchMeter({}, { signal }),
			connected: (ok, err) => {
				if (ok) return;
				this.ready = false;
				this.problem = errorText(err);
			},
			got: (m) => {
				this.ready = m.state === DeviceState.READY;
				this.problem = m.problem;
				this.reading = m.reading;
				this.recording = m.recording;
				this.interval = m.intervalSeconds;
				if (m.intervals.length) this.intervals = m.intervals;
				if (m.modes.length) this.modes = m.modes;
				if (m.reading && m.reading.function !== this.#function) {
					this.#function = m.reading.function;
					this.points = [];
					this.extremes = undefined;
				}
				if (m.history) this.#add(toPoints(m.history));
				if (m.reading) {
					const at = m.reading.at!;
					const t = Number(at.seconds) * 1000 + Math.floor(at.nanos / 1e6);
					this.#count([{ t, v: m.reading.overload ? null : m.reading.value }]);
				}
			}
		});
	}

	#add(points: Point[]) {
		const last = this.points.at(-1)?.t ?? -Infinity;
		const fresh = points.filter((p) => p.t > last);
		if (!fresh.length) return;
		this.points = [...this.points, ...fresh].slice(-most);
		this.#count(fresh);
	}

	#count(points: Point[]) {
		const fresh = points.filter((p) => p.t > this.#counted);
		if (!fresh.length) return;
		this.#counted = fresh.at(-1)!.t;
		const e = { ...(this.extremes ?? { min: Infinity, max: -Infinity, sum: 0, count: 0, since: fresh[0]!.t }) };
		for (const { v } of fresh) {
			if (v === null) continue;
			e.min = Math.min(e.min, v);
			e.max = Math.max(e.max, v);
			e.sum += v;
			e.count++;
		}
		this.extremes = e;
	}

	resetExtremes() {
		this.extremes = undefined;
	}
}

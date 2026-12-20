// What the multimeter's pages share. Pure: no Svelte in here.
import { MeterFunction, RecordingState, type MeterPoints } from '../gen/messwerk/v1/meter_pb.js';

interface Look {
	label: string;
	/** What stands on the key: the kind of current, and what is measured. */
	kind?: string;
	short: string;
	/** The unit of a value without its prefix. */
	unit: string;
	hint?: string;
}

const current = 'For current the red lead belongs into a current socket. Never measure across a voltage source like that.';

export const functions: Partial<Record<MeterFunction, Look>> = {
	[MeterFunction.VOLT_DC]: { label: 'DC voltage', kind: 'DC', short: 'V', unit: 'V' },
	[MeterFunction.VOLT_AC]: { label: 'AC voltage', kind: 'AC', short: 'V', unit: 'V' },
	[MeterFunction.MILLIAMP_DC]: { label: 'DC current, milliamperes', kind: 'DC', short: 'mA', unit: 'A', hint: current },
	[MeterFunction.MILLIAMP_AC]: { label: 'AC current, milliamperes', kind: 'AC', short: 'mA', unit: 'A', hint: current },
	[MeterFunction.AMP_DC]: { label: 'DC current, amperes', kind: 'DC', short: 'A', unit: 'A', hint: current },
	[MeterFunction.AMP_AC]: { label: 'AC current, amperes', kind: 'AC', short: 'A', unit: 'A', hint: current },
	[MeterFunction.OHM]: { label: 'Resistance', short: 'Ω', unit: 'Ω' },
	[MeterFunction.CONTINUITY]: { label: 'Continuity', short: 'Beep', unit: 'Ω' },
	[MeterFunction.DIODE]: { label: 'Diode', short: 'Diode', unit: 'V' },
	[MeterFunction.CAPACITANCE]: { label: 'Capacitance', short: 'F', unit: 'F' },
	[MeterFunction.TEMPERATURE]: { label: 'Temperature', short: '°C', unit: '°C' }
};
export const look = (f: MeterFunction): Look => functions[f] ?? { label: 'Unknown', short: '?', unit: '' };

export const recordingStates: Record<RecordingState, { label: string; ink: string }> = {
	[RecordingState.UNSPECIFIED]: { label: 'Unknown', ink: '' },
	[RecordingState.RUNNING]: { label: 'Recording', ink: 'text-stop' },
	[RecordingState.FINISHED]: { label: 'Finished', ink: 'text-muted-foreground' },
	[RecordingState.INTERRUPTED]: { label: 'Interrupted', ink: 'text-warning' }
};

/** "10 s", "5 min": time between two points. 0 is every reading, and the meter takes two a second. */
export function interval(seconds: number): string {
	if (seconds <= 0) return '2 per s';
	if (seconds % 3600 === 0) return `${seconds / 3600} h`;
	if (seconds % 60 === 0) return `${seconds / 60} min`;
	return `${seconds} s`;
}

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;
const lengths = [1, 2, 5, 10, 20, 30].map((n) => n * minute).concat([1, 2, 3, 6, 12].map((n) => n * hour), [1, 2, 3, 7, 14, 30, 90].map((n) => n * day));

/** How much of the curve can be shown, in milliseconds: from some 100 points up to all that the server keeps. */
export function spans(seconds: number): number[] {
	const every = seconds > 0 ? seconds * 1000 : 500;
	const fit = lengths.filter((l) => l >= every * 100 && l <= every * 1200);
	return fit.length ? fit : [every * 100];
}

/** "10 min", "6 h", "3 d". */
export function spanText(ms: number): string {
	const [size, unit] = ms % day === 0 ? [day, 'd'] : ms % hour === 0 ? [hour, 'h'] : [minute, 'min'];
	return `${Math.round(ms / size)} ${unit}`;
}

/** Milliseconds without a point that are a gap in the curve. */
export const gapOf = (seconds: number) => Math.max(5_000, seconds * 2_500);

export interface Point {
	/** Milliseconds since 1970. */
	t: number;
	/** null where the meter showed "OL". */
	v: number | null;
}

export function toPoints(p: MeterPoints | undefined): Point[] {
	return p ? p.atMs.map((t, i) => ({ t: Number(t), v: Number.isNaN(p.value[i]!) ? null : p.value[i]! })) : [];
}

/** Lowest, highest and average of what could be measured. */
export function summary(points: Point[]) {
	let [n, sum, min, max] = [0, 0, Infinity, -Infinity];
	for (const { v } of points) {
		if (v === null) continue;
		n++;
		sum += v;
		min = Math.min(min, v);
		max = Math.max(max, v);
	}
	return n ? { min, max, mean: sum / n } : undefined;
}

/** How much of a range like "60 mV" a value is, from 0 to 1; undefined if nobody can know. */
export function share(value: number, range: string): number | undefined {
	const m = range.match(/^([\d.]+)\s*([nµumkM]?)/);
	if (!m || !Number(m[1])) return;
	const factor = { n: 1e-9, µ: 1e-6, u: 1e-6, m: 1e-3, '': 1, k: 1e3, M: 1e6 }[m[2]!]!;
	return Math.min(Math.abs(value) / (Number(m[1]) * factor), 1);
}

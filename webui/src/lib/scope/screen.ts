// What the oscilloscope's screen shows, and how it is drawn. The screen is
// dark in every theme, like the real thing. No Svelte in here.
import type { ScopeFrame, ScopeSettings, ScopeTrace } from '../gen/messwerk/v1/scope_pb.js';

export const columns = 10;
export const rows = 8;

// The colours of look.css; a canvas needs them as they are.
export const ground = '#050606';
/** Channel 1 and 2. */
export const traceColors = ['#f2c811', '#35b8e6'];
export const triggerColor = '#ff8a3d';

/** Seconds per field. */
export const timePerDiv = (s: ScopeSettings) => Number(s.timePerDivNs) / 1e9;
/** Volts per field at the probe's tip. */
export const voltsPerDiv = (s: ScopeSettings, channel: number) => {
	const c = s.channels[channel - 1]!;
	return c.voltsPerDiv * c.probe;
};
export const rolls = (s: ScopeSettings) => Number(s.timePerDivNs) >= 50e6;

/** The time at the left edge, seen from the trigger. */
export const screenStart = (s: ScopeSettings) => -columns * timePerDiv(s) * (rolls(s) ? 1 : s.trigger!.position);

/** Where a voltage is, from 0 (top) to 1. */
export function voltsToY(s: ScopeSettings, channel: number, volts: number): number {
	return 0.5 - (volts / voltsPerDiv(s, channel) + s.channels[channel - 1]!.position) / rows;
}

/** Where a time is, from 0 (left) to 1. */
export function timeToX(s: ScopeSettings, seconds: number): number {
	return (seconds - screenStart(s)) / (columns * timePerDiv(s));
}

/** What a trace shows at a time: a voltage, or the lowest and the highest of a point. */
export function at(frame: ScopeFrame, trace: ScopeTrace, seconds: number): [low: number, high: number] | undefined {
	const i = Math.round((seconds - frame.start) / frame.step);
	if (i < 0 || i >= trace.low.length) return;
	const a = trace.low[i]! * trace.scale + trace.offset;
	const b = (trace.high.length ? trace.high[i]! : trace.low[i]!) * trace.scale + trace.offset;
	return a <= b ? [a, b] : [b, a];
}

/** One sentence about the state, as the instrument's display has it. */
export function status(v: { ready: boolean; running: boolean; single: boolean; waiting: boolean; frame?: ScopeFrame }) {
	if (!v.ready) return 'Not connected';
	if (!v.running) return 'Stopped';
	if (v.waiting) return 'Waiting for the trigger';
	if (!v.frame) return 'Waiting for the first picture';
	if (v.frame.rolling) return 'Rolling';
	return v.frame.triggered ? 'Triggered' : 'No trigger';
}

function grid(g: CanvasRenderingContext2D, w: number, h: number) {
	const line = (x0: number, y0: number, x1: number, y1: number) => {
		g.moveTo(Math.round(x0) + 0.5, Math.round(y0) + 0.5);
		g.lineTo(Math.round(x1) + 0.5, Math.round(y1) + 0.5);
	};
	g.lineWidth = 1;
	g.strokeStyle = '#24292c';
	g.beginPath();
	for (let i = 1; i < columns; i++) line((i * w) / columns, 0, (i * w) / columns, h);
	for (let i = 1; i < rows; i++) line(0, (i * h) / rows, w, (i * h) / rows);
	g.stroke();
	// The middle, with five marks to a field.
	g.strokeStyle = '#454d52';
	g.beginPath();
	line(w / 2, 0, w / 2, h);
	line(0, h / 2, w, h / 2);
	for (let i = 1; i < columns * 5; i++) line((i * w) / columns / 5, h / 2 - 3, (i * w) / columns / 5, h / 2 + 3);
	for (let i = 1; i < rows * 5; i++) line(w / 2 - 3, (i * h) / rows / 5, w / 2 + 3, (i * h) / rows / 5);
	g.stroke();
}

/** Draws the whole screen, w by h in CSS pixels. */
export function draw(g: CanvasRenderingContext2D, w: number, h: number, s: ScopeSettings, frame: ScopeFrame | undefined) {
	g.fillStyle = ground;
	g.fillRect(0, 0, w, h);
	grid(g, w, h);
	if (!frame) return;
	g.lineJoin = 'round';
	for (const t of [...frame.traces].reverse()) {
		if (!s.channels[t.channel - 1]?.on) continue;
		const perPoint = (frame.step / (columns * timePerDiv(s))) * w;
		const x0 = timeToX(s, frame.start) * w;
		const y = (sample: number) => voltsToY(s, t.channel, sample * t.scale + t.offset) * h;
		// Only what is on the screen, with one point more on each side.
		const from = Math.max(0, Math.floor(-x0 / perPoint) - 1);
		const to = Math.min(t.low.length, Math.ceil((w - x0) / perPoint) + 2);
		g.strokeStyle = traceColors[t.channel - 1]!;
		g.lineWidth = t.high.length ? 1.25 : 2;
		g.beginPath();
		for (let i = from; i < to; i++) {
			const x = x0 + i * perPoint;
			g.lineTo(x, y(t.low[i]!));
			if (t.high.length) g.lineTo(x, y(t.high[i]!));
		}
		g.stroke();
	}
}

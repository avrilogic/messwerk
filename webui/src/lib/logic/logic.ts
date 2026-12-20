// What the logic analyzer's page shows, and how it is drawn. Pure.
import type { LogicCapture, LogicMessage, LogicWord } from '../gen/messwerk/v1/logic_pb.js';
import { prefixOf, si, ticks } from '../units.js';

export const channelCount = 16;

/** The part of a capture that is on the screen, in samples. */
export interface Part {
	from: number;
	to: number;
}

/** The levels of all channels in strips of the same width. */
export interface Waves extends Part {
	low: Uint16Array;
	high: Uint16Array;
}

export const channelsOf = (mask: number) => Array.from({ length: channelCount }, (_, i) => i).filter((i) => (mask >> i) & 1);

/** Keeps a part within the capture, and no closer than a few samples. */
export function within({ from, to }: Part, samples: number): Part {
	const size = Math.min(Math.max(to - from, 8), samples);
	const start = Math.min(Math.max(from, 0), samples - size);
	return { from: start, to: start + size };
}

/** Makes a part larger or smaller around a place, from 0 (left) to 1. */
export function zoom(p: Part, by: number, at: number, samples: number): Part {
	const size = Math.min(Math.max((p.to - p.from) * by, 8), samples);
	const middle = p.from + (p.to - p.from) * at;
	return within({ from: middle - size * at, to: middle + size * (1 - at) }, samples);
}

export const move = (p: Part, by: number, samples: number): Part => within({ from: p.from + by, to: p.to + by }, samples);

/** Seconds, seen from the trigger or else from the start. */
export const secondsAt = (c: LogicCapture, sample: number) => (sample - (c.trigger ?? 0)) / c.settings!.rate;

/** Two bytes a strip, the low one first. */
export const toLevels = (b: Uint8Array) => Uint16Array.from({ length: b.length / 2 }, (_, i) => b[2 * i]! | (b[2 * i + 1]! << 8));

/**
 * The pulse of a channel at a place: where it begins and ends, and where the
 * next one ends, as exactly as the strips know it.
 */
export function pulse(w: Waves, channel: number, sample: number): { from?: number; to?: number; next?: number } | undefined {
	const n = w.low.length;
	const strip = (w.to - w.from) / n;
	const i = Math.floor((sample - w.from) / strip);
	if (i < 0 || i >= n) return;
	const bit = 1 << channel;
	const level = (k: number) => (w.low[k]! & bit ? (w.high[k]! & bit ? 2 : 0) : 1);
	const now = level(i);
	if (now === 2) return;
	const ends = (k: number, is: number, by: number) => {
		while (k >= 0 && k < n && level(k) === is) k += by;
		return k;
	};
	const [a, b] = [ends(i, now, -1), ends(i, now, 1)];
	const c = b < n && level(b) !== 2 ? ends(b, 1 - now, 1) : n;
	const place = (k: number) => w.from + k * strip;
	return { from: a < 0 ? undefined : place(a + 1), to: b < n ? place(b) : undefined, next: c < n ? place(c) : undefined };
}

export type Format = 'hex' | 'text' | 'decimal';
export const formats: Record<Format, string> = { hex: 'Hex', text: 'Text', decimal: 'Decimal' };

export function wordText(value: number, bits: number, format: Format): string {
	if (format === 'decimal') return String(value);
	if (format === 'text' && value >= 0x20 && value < 0x7f) return String.fromCharCode(value);
	return value.toString(16).toUpperCase().padStart(Math.ceil(bits / 4), '0');
}

/** The address that begins an I²C message, with its direction. */
export function address(w: LogicWord, short = false): string {
	const direction = w.value & 1 ? 'read' : 'write';
	return `${(w.value >> 1).toString(16).toUpperCase().padStart(2, '0')} ${short ? direction[0]!.toUpperCase() : direction}`;
}

export type Protocol = 'uart' | 'i2c' | 'spi';

/** A message as a line of the list: who, and what. */
export function line(m: LogicMessage, protocol: Protocol, bits: number, format: Format): { who: string; what: string; wrong: string } {
	const text = (list: LogicWord[]) =>
		format === 'text'
			? list.map((w) => (w.value >= 0x20 && w.value < 0x7f ? String.fromCharCode(w.value) : '·')).join('')
			: list.map((w) => wordText(w.value, bits, format)).join(' ');
	const problem = [...m.words, ...m.wordsIn].find((w) => w.problem)?.problem ?? (m.open ? 'cut off' : '');
	if (protocol === 'i2c') {
		const [a, ...data] = m.words;
		if (!a) return { who: 'start', what: '', wrong: 'nothing follows' };
		return { who: address(a), what: text(data), wrong: a.refused ? 'nobody answers' : problem };
	}
	if (protocol === 'spi') {
		return { who: m.words.length ? 'out' : 'in', what: text(m.words.length ? m.words : m.wordsIn) + (m.words.length && m.wordsIn.length ? `  in ${text(m.wordsIn)}` : ''), wrong: problem };
	}
	return { who: `${m.words.length} byte${m.words.length === 1 ? '' : 's'}`, what: text(m.words), wrong: problem };
}

/** Times near each other, all with the same prefix: "1.2 ms". */
export function timeLabels(low: number, high: number, wanted: number): { at: number; text: string }[] {
	const list = ticks(low, high, wanted);
	if (list.length < 2) return [];
	const [factor, prefix] = prefixOf(Math.max(Math.abs(low), Math.abs(high)), 's');
	const digits = Math.max(0, -Math.floor(Math.log10((list[1]! - list[0]!) / factor) + 1e-9));
	return list.map((at) => ({ at, text: `${(Math.abs(at) < 1e-15 ? 0 : at / factor).toFixed(digits)} ${prefix}s` }));
}

export const length = (seconds: number) => si(seconds, 's', 4);

export const colours = {
	wave: '#9fb0ba',
	/** The lines a decoder reads: clock or only line, data, the other data, select. */
	used: ['#5fd06c', '#e8eaeb', '#7fb4ff', '#ffb454'],
	words: ['#e8eaeb', '#7fb4ff'],
	address: '#7fb4ff',
	wrong: '#ff7a63'
};

export interface Lane {
	channel: number;
	name: string;
	colour: string;
}

export interface Picture {
	capture: LogicCapture;
	part: Part;
	waves?: Waves;
	lanes: Lane[];
	messages: LogicMessage[];
	/** How many lanes the words need: none, one, or two for SPI. */
	words: number;
	label: (w: LogicWord, first: boolean, line: number) => { text: string; colour: string };
}

export const axis = 22;
const wordLane = 30;

/** Where the lanes of the channels end and how high one is. */
export function laneHeight(h: number, lanes: number, words: number): number {
	return Math.min(64, (h - axis - words * wordLane) / Math.max(lanes, 1));
}

export function draw(g: CanvasRenderingContext2D, w: number, h: number, p: Picture) {
	const { capture: c, part, waves, lanes } = p;
	const x = (sample: number) => ((sample - part.from) / (part.to - part.from)) * w;
	const font = getComputedStyle(g.canvas).fontFamily;
	g.fillStyle = '#050606';
	g.fillRect(0, 0, w, h);

	// Time.
	g.font = `12px ${font}`;
	g.textAlign = 'center';
	g.textBaseline = 'middle';
	for (const t of timeLabels(secondsAt(c, part.from), secondsAt(c, part.to), Math.max(2, w / 110))) {
		const at = Math.round(x(t.at * c.settings!.rate + (c.trigger ?? 0))) + 0.5;
		g.fillStyle = '#1d2124';
		g.fillRect(at - 0.5, 0, 1, h - axis);
		g.fillStyle = '#a9b0b5';
		if (at > 24 && at < w - 24) g.fillText(t.text, at, h - axis / 2);
	}

	// Channels.
	const lane = laneHeight(h, lanes.length, p.words);
	lanes.forEach((l, i) => {
		const top = i * lane + Math.min(lane * 0.3, 16);
		const bottom = (i + 1) * lane - 4;
		if (waves) trace(g, waves, l, x, w, top, bottom);
		g.font = `600 ${Math.min(12, lane * 0.6)}px ${font}`;
		g.textAlign = 'left';
		const text = `${l.channel}${l.name ? ` ${l.name}` : ''}`;
		g.fillStyle = 'rgb(5 6 6 / 0.75)';
		g.fillRect(0, i * lane + 1, g.measureText(text).width + 10, Math.min(14, lane * 0.65));
		g.fillStyle = l.colour;
		g.fillText(text, 5, i * lane + Math.min(8, lane * 0.35));
	});

	// What was decoded.
	if (p.words) {
		const top = lanes.length * lane;
		g.font = `600 13px ${font}`;
		g.textAlign = 'center';
		for (const m of p.messages) {
			if (m.end < part.from || m.start > part.to) continue;
			[m.words, m.wordsIn].forEach((list, line) => {
				// Empty for SPI with one line only.
				if (!list.length) return;
				const y = top + (p.words > 1 ? line : 0) * wordLane + wordLane / 2 + 2;
				if (x(m.end) - x(m.start) < list.length * 3) {
					g.fillStyle = colours.words[line]!;
					g.fillRect(x(m.start), y - 4, Math.max(x(m.end) - x(m.start), 1.5), 8);
					return;
				}
				list.forEach((word, n) => drawWord(g, x(word.start), x(word.end), y, p.label(word, n === 0, line)));
			});
		}
	}

	// The trigger.
	if (c.trigger !== undefined) {
		const at = x(c.trigger);
		g.strokeStyle = g.fillStyle = '#ff8a3d';
		g.setLineDash([3, 3]);
		g.beginPath();
		g.moveTo(at, 0);
		g.lineTo(at, h - axis);
		g.stroke();
		g.setLineDash([]);
		g.beginPath();
		g.moveTo(at - 7, 0);
		g.lineTo(at + 7, 0);
		g.lineTo(at, 10);
		g.fill();
	}
}

function trace(g: CanvasRenderingContext2D, v: Waves, l: Lane, x: (sample: number) => number, w: number, top: number, bottom: number) {
	const n = v.low.length;
	const strip = (v.to - v.from) / n;
	const bit = 1 << l.channel;
	const first = Math.max(0, Math.floor((-x(v.from) / (x(v.to) - x(v.from))) * n) - 1);
	g.strokeStyle = g.fillStyle = l.colour;
	g.lineWidth = 1.5;
	g.beginPath();
	let last: number | undefined;
	let busy = -1; // where a stretch full of changes began
	const block = (to: number) => {
		if (busy < 0) return;
		g.globalAlpha = 0.6;
		g.fillRect(busy, top, Math.max(to - busy, 1), bottom - top);
		g.globalAlpha = 1;
		busy = -1;
	};
	for (let i = first; i < n; i++) {
		const at = x(v.from + i * strip);
		if (at > w + 2) break;
		const low = (v.low[i]! & bit) !== 0;
		const high = (v.high[i]! & bit) !== 0;
		const next = x(v.from + (i + 1) * strip);
		if (low && high) {
			if (busy < 0) busy = at;
			last = undefined;
			if (i === n - 1) block(next);
			continue;
		}
		block(at);
		const y = high ? top : bottom;
		if (last === undefined) g.moveTo(at, y);
		else if (last !== y) g.lineTo(at, y);
		g.lineTo(next, y);
		last = y;
	}
	block(Math.min(w, x(v.to)));
	g.stroke();
}

function drawWord(g: CanvasRenderingContext2D, a: number, b: number, y: number, { text, colour }: { text: string; colour: string }) {
	const [left, right, tip] = [a + 1, b - 1, Math.min(5, (b - a) / 3)];
	g.fillStyle = colour;
	g.beginPath();
	g.moveTo(left, y);
	g.lineTo(left + tip, y - 11);
	g.lineTo(right - tip, y - 11);
	g.lineTo(right, y);
	g.lineTo(right - tip, y + 11);
	g.lineTo(left + tip, y + 11);
	g.fill();
	if (g.measureText(text).width > right - left - 6) return;
	g.fillStyle = '#0b0d0e';
	g.fillText(text, (left + right) / 2, y + 0.5);
}

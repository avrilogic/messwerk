import { create } from '@bufbuild/protobuf';
import { expect, it } from 'vitest';
import { LogicCaptureSchema, LogicMessageSchema } from '../gen/messwerk/v1/logic_pb.js';
import { channelsOf, line, move, pulse, secondsAt, timeLabels, toLevels, within, wordText, zoom, type Waves } from './logic.js';

it('a part stays within the capture', () => {
	expect(within({ from: -50, to: 50 }, 1000)).toEqual({ from: 0, to: 100 });
	expect(within({ from: 950, to: 1150 }, 1000)).toEqual({ from: 800, to: 1000 });
	expect(within({ from: 0, to: 5000 }, 1000)).toEqual({ from: 0, to: 1000 });
	expect(move({ from: 100, to: 200 }, -300, 1000)).toEqual({ from: 0, to: 100 });
});

it('zooming keeps what is under the finger', () => {
	const p = zoom({ from: 0, to: 1000 }, 0.5, 0.25, 1000);
	expect(p).toEqual({ from: 125, to: 625 });
	expect(p.from + 0.25 * (p.to - p.from)).toBe(250);
	expect(zoom({ from: 500, to: 510 }, 0.001, 0.5, 1000)).toEqual({ from: 501, to: 509 });
	expect(zoom({ from: 400, to: 600 }, 100, 0.5, 1000)).toEqual({ from: 0, to: 1000 });
});

/** Waves of one channel from a drawing: _ low, - high, x both. */
const waves = (text: string, from = 0, strip = 1): Waves => ({
	from,
	to: from + text.length * strip,
	low: Uint16Array.from(text, (c) => (c === '-' ? 0 : 1)),
	high: Uint16Array.from(text, (c) => (c === '_' ? 0 : 1))
});

it('a pulse is measured', () => {
	expect(pulse(waves('___---__--', 100, 10), 0, 145)).toEqual({ from: 130, to: 160, next: 180 });
	expect(pulse(waves('___---'), 0, 1)).toEqual({ from: undefined, to: 3, next: undefined });
	expect(pulse(waves('__x__'), 0, 2)).toBeUndefined();
	expect(pulse(waves('__'), 0, 7)).toBeUndefined();
});

it('levels come as two bytes', () => {
	expect([...toLevels(Uint8Array.of(1, 0, 0, 0x80))]).toEqual([1, 0x8000]);
	expect(channelsOf(0x8005)).toEqual([0, 2, 15]);
});

it('time starts at the trigger', () => {
	const c = create(LogicCaptureSchema, { samples: 1000, trigger: 100, settings: { rate: 1000 } });
	expect(secondsAt(c, 0)).toBe(-0.1);
	expect(timeLabels(-0.0001, 0.0003, 4).map((t) => t.text)).toEqual(['-100 µs', '0 µs', '100 µs', '200 µs', '300 µs']);
});

it('words are written as asked for', () => {
	expect([wordText(0x41, 8, 'hex'), wordText(0x41, 8, 'text'), wordText(0x0a, 8, 'text'), wordText(0x41, 8, 'decimal')]).toEqual(['41', 'A', '0A', '65']);
	expect(wordText(5, 16, 'hex')).toBe('0005');
});

it('messages become lines', () => {
	const m = (words: object[], more: object = {}) => create(LogicMessageSchema, { words, ...more });
	expect(line(m([{ value: 0x78 }, { value: 0xaf }]), 'i2c', 8, 'hex')).toEqual({ who: '3C write', what: 'AF', wrong: '' });
	expect(line(m([{ value: 0x43, refused: true }]), 'i2c', 8, 'hex')).toEqual({ who: '21 read', what: '', wrong: 'nobody answers' });
	expect(line(m([{ value: 0x48 }, { value: 0x69 }, { value: 10 }]), 'uart', 8, 'text')).toEqual({ who: '3 bytes', what: 'Hi·', wrong: '' });
	expect(line(m([{ value: 1 }], { wordsIn: [{ value: 2, problem: 'incomplete' }] }), 'spi', 8, 'hex')).toEqual({
		who: 'out',
		what: '01  in 02',
		wrong: 'incomplete'
	});
});

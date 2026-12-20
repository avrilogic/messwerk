import { describe, expect, it } from 'vitest';
import { bytes, duration, round, si, ticks, toStep } from './units.js';

describe('si', () => {
	it.each([
		[0.0518, 'V', '51.8 mV'],
		[-0.0008, 'V', '-800 µV'],
		[9960, 'Ω', '9.96 kΩ'],
		[0, 'V', '0.00 V'],
		[-0.0000000001, 'V', '-0.10 nV'],
		[0.99996, 'V', '1.00 V'],
		[4.7e-8, 'F', '47.0 nF'],
		[1234567, 'Hz', '1.23 MHz'],
		[22.4, '°C', '22.4 °C'],
		[0.4, '°C', '0.40 °C'],
		[NaN, 'V', '–']
	])('%d %s', (value, unit, text) => expect(si(value, unit)).toBe(text));
	it('takes more digits', () => expect(si(1000.12, 'Hz', 6)).toBe('1.00012 kHz'));
});

it('round values stay short', () => {
	expect([0.0005, 1e-7, 2, 0.02, 10].map((v) => round(v, 's'))).toEqual(['500 µs', '100 ns', '2 s', '20 ms', '10 s']);
});

it('ticks are round and inside', () => {
	expect(ticks(0.3, 2.1, 4)).toEqual([0.5, 1, 1.5, 2]);
	expect(ticks(-1, 1, 5)).toEqual([-1, -0.5, 0, 0.5, 1]);
	expect(ticks(1, 1, 5)).toEqual([]);
});

it('durations', () => {
	expect([0, 59.9, 61, 3723].map(duration)).toEqual(['00:00', '00:59', '01:01', '1:02:03']);
});

it('leaves out digits that mean nothing', () => {
	expect(si(toStep(99.9e-9, 2e-4), 'V')).toBe('0.00 V');
	expect(si(toStep(0.03984, 0.01), 'V')).toBe('40.0 mV');
	expect(si(toStep(-1.234, 0.01), 'V')).toBe('-1.23 V');
});

it('sizes of files are short', () => {
	expect([0, 999, 1000, 35_400_000, 999_900_000, 9_600_000_000].map(bytes)).toEqual(['0 B', '999 B', '1.0 kB', '35 MB', '1.0 GB', '9.6 GB']);
});

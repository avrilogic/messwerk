import { create } from '@bufbuild/protobuf';
import { expect, it } from 'vitest';
import { MeterFunction, MeterPointsSchema } from '../gen/messwerk/v1/meter_pb.js';
import { functions, gapOf, interval, share, spans, spanText, summary, toPoints } from './meter.js';

it('knows every kind of measurement', () => {
	const all = Object.values(MeterFunction).filter((f): f is MeterFunction => typeof f === 'number' && f !== 0);
	expect(Object.keys(functions).map(Number).sort((a, b) => a - b)).toEqual(all);
});

it('what is beyond the range is a gap, not a number', () => {
	const points = toPoints(create(MeterPointsSchema, { atMs: [1n, 2n, 3n], value: [4, NaN, -2] }));
	expect(points).toEqual([
		{ t: 1, v: 4 },
		{ t: 2, v: null },
		{ t: 3, v: -2 }
	]);
	expect(summary(points)).toEqual({ min: -2, max: 4, mean: 1 });
	expect(summary([{ t: 1, v: null }])).toBeUndefined();
});

it('a value is a share of its range', () => {
	expect(share(0.03, '60 mV')).toBeCloseTo(0.5);
	expect(share(-3, '6 V')).toBe(0.5);
	expect(share(7e6, '6 MΩ')).toBe(1);
	expect(share(20, '')).toBeUndefined();
});

it('an interval reads like on an instrument', () => {
	expect([0, 1, 30, 60, 90, 600, 3600, 86400].map(interval)).toEqual(['2 per s', '1 s', '30 s', '1 min', '90 s', '10 min', '1 h', '24 h']);
});

it('the longer the interval, the longer the curve', () => {
	const texts = (s: number) => spans(s).map(spanText);
	expect(texts(0)).toEqual(['1 min', '2 min', '5 min', '10 min']);
	expect(texts(10)).toEqual(['20 min', '30 min', '1 h', '2 h', '3 h']);
	expect(texts(3600)).toEqual(['7 d', '14 d', '30 d']);
	for (const s of [0, 1, 2, 5, 10, 30, 60, 300, 600, 1800, 3600, 86400]) expect(spans(s).length, `${s} s`).toBeGreaterThan(0);
	expect(gapOf(0)).toBe(5000);
	expect(gapOf(60)).toBe(150_000);
});

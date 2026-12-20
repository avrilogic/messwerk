import { create } from '@bufbuild/protobuf';
import { expect, it } from 'vitest';
import { MeterFunction, MeterPointsSchema } from '../gen/messwerk/v1/meter_pb.js';
import { functions, share, summary, toPoints } from './meter.js';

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

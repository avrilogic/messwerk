import { expect, it } from 'vitest';
import { domain, nearest, path, timeTicks, type ChartPoint } from './chart.js';

const same = (n: number) => n;

it('leaves air around the curve, and calms a still value', () => {
	expect(domain([{ t: 0, v: 1 }, { t: 1, v: 2 }])).toEqual([0.9, 2.1]);
	const [low, high] = domain([{ t: 0, v: 5 }, { t: 1, v: 5.0001 }]);
	expect(high - low).toBeGreaterThan(0.05);
	expect(domain([{ t: 0, v: null }])).toEqual([0, 1]);
});

it('breaks the line where nothing was measured', () => {
	const points: ChartPoint[] = [
		{ t: 0, v: 1 },
		{ t: 1, v: 2 },
		{ t: 2, v: null },
		{ t: 3, v: 3 },
		{ t: 20, v: 4 }
	];
	expect(path(points, same, same, 5)).toBe('M0.0 1.0L1.0 2.0M3.0 3.0M20.0 4.0');
});

it('keeps a spike among very many points', () => {
	const points = Array.from({ length: 100_000 }, (_, t) => ({ t, v: t === 54_321 ? 99 : 0 }));
	const d = path(points, same, same, 5);
	expect(d).toContain('99.0');
	expect(d.match(/M/g)).toHaveLength(1);
	expect(d.match(/[ML]/g)!.length).toBeLessThan(1600);
});

it('finds the nearest point', () => {
	const points = [0, 10, 20].map((t) => ({ t, v: 0 }));
	expect([-5, 4, 6, 14, 99].map((t) => nearest(points, t))).toEqual([0, 0, 1, 1, 2]);
	expect(nearest([], 1)).toBe(-1);
});

it('times are round', () => {
	expect(timeTicks(1_000, 61_000, 6)).toEqual([10_000, 20_000, 30_000, 40_000, 50_000, 60_000].filter((t) => t % 10_000 === 0));
	expect(timeTicks(0, 7_200_000, 5, 0)).toEqual([0, 1_800_000, 3_600_000, 5_400_000, 7_200_000]);
});

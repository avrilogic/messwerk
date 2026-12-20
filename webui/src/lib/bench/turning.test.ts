import { expect, it, vi } from 'vitest';
import { ofList, ofNumber } from './turning.js';

it('a list is turned value by value and ends at its ends', () => {
	const set = vi.fn();
	const t = ofList('per field', [1, 2, 5], 2, (v) => `${v} V`, set);
	expect(t).toMatchObject({ text: '2 V', less: true, more: true });
	t.step(1);
	t.step(-4);
	t.list!.choose(1);
	expect(set.mock.calls).toEqual([[5], [1]]);
	expect(ofList('', [1, 2], 2, String, set).more).toBe(false);
	// The instrument may stand on something that is not in the list.
	expect(() => ofList('', [], 3, String, set).step(1)).not.toThrow();
});

it('a number goes in round steps', () => {
	const set = vi.fn();
	const turn = (value: number) => ofNumber('level', { value, min: -1, max: 1, step: 0.1 }, (v) => `${v} V`, set);
	turn(0.3).step(1);
	turn(0.34).step(1);
	turn(0.34).step(-1);
	turn(0.95).step(5);
	expect(set.mock.calls.map(([v]) => v)).toEqual([0.4, 0.4, 0.3, 1]);
});

it('a number can be written', () => {
	const set = vi.fn();
	const t = ofNumber('level', { value: 0, min: -1, max: 1, step: 0.1 }, String, set);
	for (const text of ['0,25', ' ', 'x', '7']) t.number!.write(text);
	expect(set.mock.calls.map(([v]) => v)).toEqual([0.25, 1]);
});

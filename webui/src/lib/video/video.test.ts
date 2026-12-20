import { expect, it } from 'vitest';
import { lasts, rateText, shapeOf, span, withValue } from './video.js';

it('a picture has the shape of its screen, not of its pixels', () => {
	expect(shapeOf({ shape: '4:3', width: 720, height: 576 })).toBeCloseTo(4 / 3);
	expect(shapeOf({ shape: '16:9', width: 720, height: 576 })).toBeCloseTo(16 / 9);
	expect(shapeOf({ shape: '', width: 1280, height: 720 })).toBeCloseTo(16 / 9);
	expect(shapeOf({ shape: '', width: 0, height: 0 })).toBeCloseTo(4 / 3);
});

it('times read well', () => {
	expect([0, 30, 60, 300, 3600, 5400].map(span)).toEqual(['Never', '30 s', '1 min', '5 min', '1 h', '1 h 30 min']);
	expect([25, 29.97, 30.000001].map(rateText)).toEqual(['25', '29.97', '30']);
});

it('a list has the present value', () => {
	expect(withValue([0, 30, 60], 30)).toEqual([0, 30, 60]);
	expect(withValue([0, 30, 60], 45)).toEqual([0, 30, 45, 60]);
});

it('how long the disk lasts', () => {
	expect(lasts(9600e6, 60e6, 60)).toBe('2 h 40 min');
	expect(lasts(50e6, 60e6, 60)).toBe('50 s');
	expect([lasts(9600e6, 1e6, 3), lasts(9600e6, 0, 60), lasts(9600e6, 1e6, 60)]).toEqual(['', '', '']);
});

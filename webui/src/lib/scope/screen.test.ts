import { create } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';
import { ScopeFrameSchema, ScopeSettingsSchema } from '../gen/messwerk/v1/scope_pb.js';
import { at, screenStart, status, timeToX, voltsToY } from './screen.js';

const settings = create(ScopeSettingsSchema, {
	channels: [
		{ on: true, voltsPerDiv: 0.5, probe: 10, position: -2 },
		{ on: false, voltsPerDiv: 1, probe: 1 }
	],
	timePerDivNs: 200_000n,
	trigger: { source: 1, position: 0.2 }
});

it('zero volts lies at the position, and the probe counts', () => {
	expect(voltsToY(settings, 1, 0)).toBeCloseTo(0.75);
	expect(voltsToY(settings, 1, 5)).toBeCloseTo(0.625); // 5 V at the tip are one field
	expect(voltsToY(settings, 2, 4)).toBeCloseTo(0);
});

it('the trigger is where it was put, the newest sample on the right', () => {
	expect(timeToX(settings, 0)).toBeCloseTo(0.2);
	const rolling = { ...settings, timePerDivNs: 100_000_000n };
	expect(screenStart(rolling)).toBeCloseTo(-1);
	expect(timeToX(rolling, 0)).toBeCloseTo(1);
});

describe('a value under the pointer', () => {
	const frame = create(ScopeFrameSchema, {
		start: -1,
		step: 0.5,
		traces: [
			{ channel: 1, low: new Uint8Array([0, 10, 20]), scale: 0.1, offset: -1 },
			{ channel: 2, low: new Uint8Array([1, 2]), high: new Uint8Array([3, 5]), scale: -1 }
		]
	});
	it('is one sample', () => expect(at(frame, frame.traces[0]!, -0.4)).toEqual([0, 0]));
	it('or a span, the right way round although inverted', () => expect(at(frame, frame.traces[1]!, -0.6)).toEqual([-5, -2]));
	it('or nothing beside the trace', () => expect(at(frame, frame.traces[1]!, 0.5)).toBeUndefined());
});

it('says what it is doing', () => {
	const v = { ready: true, running: true, single: false, waiting: false };
	expect(status({ ...v, ready: false })).toBe('Not connected');
	expect(status({ ...v, running: false })).toBe('Stopped');
	expect(status({ ...v, waiting: true })).toBe('Waiting for the trigger');
	expect(status({ ...v, frame: create(ScopeFrameSchema, { triggered: true }) })).toBe('Triggered');
});

// User stories 3 to 5 of specs/001-bench, with the simulated oscilloscope:
// 1 kHz between 0 and 2 V on channel 1, 2 kHz on channel 2.
import { clone, create } from '@bufbuild/protobuf';
import { Code } from '@connectrpc/connect';
import { beforeEach, describe, expect, it } from 'vitest';
import { DeviceState } from '../../src/lib/gen/messwerk/v1/device_pb.js';
import {
	ScopeRun,
	ScopeSettingsSchema,
	ScopeSlope,
	ScopeTriggerMode,
	type ScopeSettings,
	type WatchScopeResponse
} from '../../src/lib/gen/messwerk/v1/scope_pb.js';
import { Browser, refused, seen } from './client.js';

const usual = create(ScopeSettingsSchema, {
	channels: [
		{ on: true, voltsPerDiv: 1, probe: 1 },
		{ on: false, voltsPerDiv: 1, probe: 1 }
	],
	timePerDivNs: 500_000n,
	trigger: { source: 1, slope: ScopeSlope.RISING, mode: ScopeTriggerMode.AUTO, level: 1, position: 0.5 }
});

const me = new Browser();
beforeEach(async () => {
	await me.scopes.setScopeSettings({ settings: usual });
	await me.scopes.runScope({ run: ScopeRun.RUN });
});

const watch = (fits: (m: WatchScopeResponse) => boolean) => seen((signal) => me.scopes.watchScope({}, { signal }), fits);
const set = async (how: (s: ScopeSettings) => void) => {
	const settings = clone(ScopeSettingsSchema, usual);
	how(settings);
	await me.scopes.setScopeSettings({ settings });
};
/** A picture taken after now: the first message may still hold an older one. */
async function picture(fits: (m: WatchScopeResponse) => boolean = () => true) {
	let first = true;
	return (await watch((m) => !!m.frame && !(first && !(first = false)) && fits(m))).frame!;
}

it('says at first what can be chosen', async () => {
	const m = await watch(() => true);
	expect(m.voltsPerDiv).toContain(0.5);
	expect(m.timePerDivNs).toContain(500_000n);
});

describe('a signal', () => {
	it('stands still and is measured', async () => {
		const m = await watch((m) => !!m.frame?.triggered);
		expect(m).toMatchObject({ state: DeviceState.READY, running: true });
		const f = m.frame!;
		expect(f.start).toBeCloseTo(-0.0025, 4);
		const v = f.traces[0]!.measurements!;
		expect(v.frequency).toBeCloseTo(1000, -1);
		expect(v.max - v.min).toBeCloseTo(2, 0);
		expect(v.duty).toBeCloseTo(0.5, 1);
	});

	it('is shown on both channels', async () => {
		await set((s) => (s.channels[1]!.on = true));
		const f = await picture((m) => m.frame!.traces.length === 2);
		expect(f.traces.map((t) => t.channel)).toEqual([1, 2]);
		expect(f.traces[1]!.measurements!.frequency).toBeCloseTo(2000, -2);
	});

	it('counts the probe', async () => {
		await set((s) => {
			s.channels[0]!.probe = 10;
			s.trigger!.level = 10;
		});
		const f = await picture((m) => m.frame!.traces[0]!.measurements!.max > 10);
		expect(f.triggered).toBe(true);
		expect(f.traces[0]!.measurements!.max).toBeCloseTo(20, -1);
	});

	it('waits for a trigger in normal mode', async () => {
		await set((s) => {
			s.trigger!.mode = ScopeTriggerMode.NORMAL;
			s.trigger!.level = 4;
		});
		await watch((m) => m.waiting);
	});

	it('rolls when the time per field is long', async () => {
		await set((s) => (s.timePerDivNs = 50_000_000n));
		const f = await picture((m) => m.frame!.rolling);
		expect(f.start).toBeLessThan(0);
	});
});

describe('run, stop and single', () => {
	it('stops and keeps the picture with every sample', async () => {
		await picture();
		await me.scopes.runScope({ run: ScopeRun.STOP });
		const m = await watch((m) => !m.running);
		const { frame } = await me.scopes.getScopeCapture({});
		expect(m.frame!.traces).toHaveLength(1);
		expect(frame!.traces[0]!.low.length).toBeGreaterThan(m.frame!.traces[0]!.low.length);
		expect(frame!.step).toBeCloseTo(1 / frame!.sampleRate, 12);
	});
	it('stops by itself after a single picture', async () => {
		await me.scopes.runScope({ run: ScopeRun.SINGLE });
		const m = await watch((m) => !m.running);
		expect(m.single).toBe(false);
		expect(m.frame!.triggered).toBe(true);
	});
	it('has to be told what to do', () => refused(me.scopes.runScope({}), Code.InvalidArgument));
});

it('finds a signal by itself', async () => {
	await set((s) => {
		s.channels[0]!.on = false;
		s.channels[1]!.on = true;
		s.trigger!.source = 2;
		s.timePerDivNs = 100n;
	});
	await me.scopes.autoSetScope({});
	const m = await watch((m) => !!m.frame?.triggered && m.frame.traces.length === 2);
	expect(m.settings!.channels.map((c) => c.on)).toEqual([true, true]);
	expect(Number(m.settings!.timePerDivNs)).toBeGreaterThan(50_000);
});

it('does not take a signal for zero', async () => {
	expect(await refused(me.scopes.zeroScope({ channel: 1 }), Code.FailedPrecondition)).toContain('ground');
	await refused(me.scopes.zeroScope({ channel: 3 }), Code.InvalidArgument);
});

it('refuses settings that the instrument does not have', async () => {
	await refused(me.scopes.setScopeSettings({}), Code.InvalidArgument);
	await refused(set((s) => (s.channels[0]!.voltsPerDiv = 3)), Code.InvalidArgument);
	await refused(set((s) => (s.trigger!.slope = ScopeSlope.UNSPECIFIED)), Code.InvalidArgument);
	await refused(set((s) => (s.channels[0]!.on = false)), Code.InvalidArgument);
});

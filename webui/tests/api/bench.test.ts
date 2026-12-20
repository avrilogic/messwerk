// User story 3 of specs/003-agents-and-logic: one stream for the bar at the
// bottom of every page.
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { afterEach, expect, it } from 'vitest';
import { DeviceState } from '../../src/lib/gen/messwerk/v1/device_pb.js';
import type { WatchBenchResponse } from '../../src/lib/gen/messwerk/v1/bench_pb.js';
import { LogicDoing } from '../../src/lib/gen/messwerk/v1/logic_pb.js';
import { ScopeRun } from '../../src/lib/gen/messwerk/v1/scope_pb.js';
import { Browser, seen } from './client.js';

const me = new Browser();
const watch = (fits: (m: WatchBenchResponse) => boolean) => seen((signal) => me.benches.watchBench({}, { signal }), fits);
afterEach(() => me.scopes.runScope({ run: ScopeRun.RUN }));

it('sums up all instruments', async () => {
	const m = await watch((m) => !!m.meter?.text && !!m.video?.devices);
	expect(m.scope).toMatchObject({ state: DeviceState.READY, running: true });
	expect(m.logic).toMatchObject({ state: DeviceState.READY, doing: LogicDoing.NOTHING });
	expect(m.meter).toMatchObject({ state: DeviceState.READY });
	expect(m.meter!.unit).not.toBe('');
	expect(m.free).toBeGreaterThan(0n);
});

it('follows what they do', async () => {
	await me.scopes.runScope({ run: ScopeRun.STOP });
	await watch((m) => m.scope?.running === false);

	const { recording } = await me.meters.startRecording({ name: 'For the bar' });
	const m = await watch((m) => !!m.meter?.recordingSince);
	// The browser counts on from there, so it has to be the start itself.
	expect(timestampDate(m.meter!.recordingSince!)).toEqual(timestampDate(recording!.startedAt!));
	await me.meters.stopRecording({ id: recording!.id });
	await watch((m) => !m.meter?.recordingSince);
});

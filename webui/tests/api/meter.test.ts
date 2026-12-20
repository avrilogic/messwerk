// User stories 1, 2 and 6 of specs/001-bench, with the simulated multimeter.
import { Code } from '@connectrpc/connect';
import { describe, expect, it } from 'vitest';
import { DeviceState } from '../../src/lib/gen/messwerk/v1/device_pb.js';
import { MeterFunction, RecordingState, type WatchMeterResponse } from '../../src/lib/gen/messwerk/v1/meter_pb.js';
import { Browser, refused, seen } from './client.js';

const me = new Browser();
const other = new Browser();

const watch = (fits: (m: WatchMeterResponse) => boolean, b = me) =>
	seen((signal) => me.meters.watchMeter({}, { signal }), fits);

describe('reading', () => {
	it('shows a value with its unit, and the last minutes', async () => {
		await me.meters.selectMeterMode({ function: MeterFunction.VOLT_DC });
		const m = await watch((m) => m.reading?.function === MeterFunction.VOLT_DC);
		expect(m.state).toBe(DeviceState.READY);
		expect(m.reading).toMatchObject({ unit: 'V', range: '6 V', autoRange: true, overload: false });
		expect(Number(m.reading!.text)).toBeCloseTo(m.reading!.value, 3);
		expect(m.modes).toHaveLength(11);
		expect(m.history!.value.length).toBeGreaterThan(0);
		expect(m.history!.atMs).toHaveLength(m.history!.value.length);
	});

	it('says OL above the range, also in the curve', async () => {
		await me.meters.selectMeterMode({ function: MeterFunction.VOLT_DC, range: '60 mV' });
		const m = await watch((m) => m.reading?.range === '60 mV');
		expect(m.reading).toMatchObject({ text: 'OL', overload: true, autoRange: false });
		expect(m.history!.value.at(-1)).toBeNaN();
	});
});

describe('switching', () => {
	it('changes the kind of measurement for everybody', async () => {
		await me.meters.selectMeterMode({ function: MeterFunction.OHM });
		const m = await watch((m) => m.reading?.function === MeterFunction.OHM, other);
		expect(m.reading).toMatchObject({ unit: 'kΩ', range: '60 kΩ' });
	});

	it('refuses what the meter does not have', async () => {
		await refused(me.meters.selectMeterMode({}), Code.InvalidArgument);
		await refused(me.meters.selectMeterMode({ function: MeterFunction.OHM, range: '6 V' }), Code.InvalidArgument);
	});

	it('measures relative to the present value', async () => {
		await me.meters.selectMeterMode({ function: MeterFunction.VOLT_DC });
		await me.meters.setMeterRelative({ relative: true });
		const m = await watch((m) => !!m.reading?.relative);
		expect(Math.abs(m.reading!.value)).toBeLessThan(0.1);
		await me.meters.setMeterRelative({ relative: false });
		await watch((m) => m.reading?.relative === false);
	});
});

describe('the interval', () => {
	it('thins out the curve and recordings, not the display', async () => {
		await me.meters.selectMeterMode({ function: MeterFunction.VOLT_DC });
		const first = await watch((m) => m.reading?.function === MeterFunction.VOLT_DC);
		expect(first.intervalSeconds).toBe(0);
		expect(first.intervals).toEqual([...first.intervals].sort((a, b) => a - b));
		await me.meters.setMeterInterval({ seconds: 3600 });
		expect((await watch((m) => m.intervalSeconds === 3600, other)).intervalSeconds).toBe(3600);

		const { recording } = await me.meters.startRecording({ name: 'Slow' });
		const id = recording!.id;
		expect(recording!.intervalSeconds).toBe(3600);
		await watch((m) => Number(m.recording?.points ?? 0) === 1);
		const then = (await watch((m) => !!m.reading)).reading!.at!;
		await watch((m) => m.reading!.at!.seconds > then.seconds + 1n);
		await refused(me.meters.setMeterInterval({ seconds: 0 }), Code.FailedPrecondition);
		await me.meters.stopRecording({ id });
		const read = await me.meters.getRecording({ id });
		expect(read.recording!.intervalSeconds).toBe(3600);
		expect(read.points!.value).toHaveLength(1);

		await refused(me.meters.setMeterInterval({ seconds: -1 }), Code.InvalidArgument);
		await refused(me.meters.setMeterInterval({ seconds: 86_401 }), Code.InvalidArgument);
		await me.meters.setMeterInterval({ seconds: 0 });
	});

	it('sends what is added to the curve', async () => {
		let points = 0;
		await seen(
			(signal) => me.meters.watchMeter({}, { signal }),
			(m) => {
				const n = m.history?.atMs.length ?? 0;
				if (points) expect(n).toBeLessThanOrEqual(2);
				points += n;
				return points > 0 && n === 1 && points > 2;
			}
		);
	});
});

describe('a recording', () => {
	it('runs by itself and can be read later', async () => {
		await me.meters.selectMeterMode({ function: MeterFunction.VOLT_DC });
		await watch((m) => m.reading?.function === MeterFunction.VOLT_DC);
		const { recording } = await me.meters.startRecording({ name: ' Battery ' });
		const id = recording!.id;
		expect(recording).toMatchObject({ name: 'Battery', state: RecordingState.RUNNING, function: MeterFunction.VOLT_DC });

		const mine = await watch((m) => Number(m.recording?.points ?? 0) >= 2);
		expect(mine.recording!.id).toBe(id);
		const theirs = await watch((m) => !!m.recording, other);
		expect(theirs.recording).toMatchObject({ id, name: 'Battery', state: RecordingState.RUNNING });

		// Meanwhile the meter stays with what is recorded, and there is no second one.
		await refused(me.meters.selectMeterMode({ function: MeterFunction.OHM }), Code.FailedPrecondition);
		await refused(me.meters.setMeterRelative({ relative: true }), Code.FailedPrecondition);
		await refused(other.meters.startRecording({ name: 'x' }), Code.FailedPrecondition);
		await refused(me.meters.deleteRecording({ id, version: 1n }), Code.FailedPrecondition);

		const stopped = (await me.meters.stopRecording({ id })).recording!;
		expect(stopped.state).toBe(RecordingState.FINISHED);
		await refused(me.meters.stopRecording({ id }), Code.FailedPrecondition);

		const read = await me.meters.getRecording({ id });
		expect(read.points!.value.length).toBeGreaterThanOrEqual(2);
		expect(read.points!.value[0]).toBeCloseTo(5, 0);
		expect(Number(read.recording!.points)).toBe(read.points!.value.length);
		expect((await me.meters.listRecordings({})).recordings.map((r) => r.id)).toContain(id);

		// It belongs to the bench, not to a browser.
		expect((await other.meters.getRecording({ id })).recording!.name).toBe('Battery');

		const renamed = (await me.meters.renameRecording({ id, version: stopped.version, name: 'Car' })).recording!;
		expect(renamed.name).toBe('Car');
		await refused(me.meters.deleteRecording({ id, version: stopped.version }), Code.Aborted);
		await me.meters.deleteRecording({ id, version: renamed.version });
		await refused(me.meters.getRecording({ id }), Code.NotFound);
	});

	it('comes in pages', async () => {
		for (const name of ['1', '2', '3']) {
			const { recording } = await me.meters.startRecording({ name });
			await me.meters.stopRecording({ id: recording!.id });
		}
		const first = await me.meters.listRecordings({ pageSize: 2 });
		const second = await me.meters.listRecordings({ pageSize: 2, pageToken: first.nextPageToken });
		expect([...first.recordings, ...second.recordings].map((r) => r.name).slice(0, 3)).toEqual(['3', '2', '1']);
				await refused(me.meters.listRecordings({ pageSize: 101 }), Code.InvalidArgument);
		await refused(me.meters.listRecordings({ pageToken: 'x' }), Code.InvalidArgument);
	});
});

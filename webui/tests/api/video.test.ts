// User stories 2 to 7 of specs/002-files-and-video, with two simulated
// devices: a grabber whose second input shows a still picture, and a camera.
import { clone, create } from '@bufbuild/protobuf';
import { durationFromMs, durationMs, timestampDate } from '@bufbuild/protobuf/wkt';
import { Code } from '@connectrpc/connect';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
	VideoChanges,
	VideoControlKind,
	VideoEnd,
	VideoRecordingState,
	VideoSetupSchema,
	type VideoSetup,
	type WatchVideoResponse
} from '../../src/lib/gen/messwerk/v1/video_pb.js';
import { Browser, refused, seen } from './client.js';

const grabber = 'demo-grabber';
const camera = 'demo-camera';
const me = new Browser();

const watch = (device: string, fits: (m: WatchVideoResponse) => boolean = (m) => !!m.state?.live) =>
	seen((signal) => me.videos.watchVideo({ device }, { signal }), fits);
const tape = create(VideoSetupSchema, {
	input: 0,
	standard: 'PAL',
	format: 'YUYV',
	width: 360,
	height: 288,
	rate: 25,
	shape: '4:3',
	card: 'Demo'
});
/** Sets the device up and waits until it plays like that. */
async function configure(device: string, setup: VideoSetup) {
	await me.videos.configureVideo({ device, setup });
	return watch(device, (m) => !!m.state?.live && m.state.setup!.width === setup.width && m.state.setup!.input === setup.input);
}
beforeEach(async () => {
	await me.videos.setVideoRule({ device: grabber, rule: { changes: VideoChanges.NORMAL } });
	await configure(grabber, tape);
});

describe('the devices', () => {
	it('are found by themselves, with their own choices', async () => {
		const m = await watch(grabber, (m) => !!m.state?.options && m.state.live);
		expect(m.devices.map((d) => d.id)).toEqual([camera, grabber]);
		expect(m.cards.map((c) => c.id)).toEqual(['Demo']);
		expect(Number(m.free)).toBeGreaterThan(0);
		const o = m.state!.options!;
		expect(o.inputs.map((i) => i.name)).toEqual(['Composite', 'S-Video']);
		expect(o.standards).toEqual(['PAL', 'NTSC']);
		expect(o.formats[0]!.sizes.map((s) => `${s.width}x${s.height}`)).toEqual(['720x576', '360x288']);
		expect(o.controls.map((c) => c.kind)).toEqual([
			VideoControlKind.SLIDER,
			VideoControlKind.SWITCH,
			VideoControlKind.SLIDER,
			VideoControlKind.MENU,
			VideoControlKind.BUTTON
		]);
	});

	it('that is not plugged in is not an error', async () => {
		const m = await watch('nothing', () => true);
		expect(m.state).toBeUndefined();
		await refused(me.videos.startVideo({ device: 'nothing', name: 'x' }), Code.NotFound);
		await refused(me.videos.configureVideo({ device: 'nothing', setup: tape }), Code.NotFound);
		expect((await me.get('/media/live/nothing')).status).toBe(404);
	});

	it('keep their settings apart', async () => {
		const before = (await watch(camera)).state!;
		await me.videos.setVideoControl({ device: grabber, control: 1, value: 40 });
		const m = await watch(grabber, (m) => m.state?.options?.controls[0]?.value === 40);
		expect(m.state!.setup).toMatchObject({ width: 360, shape: '4:3' });
		const after = (await watch(camera)).state!;
		expect(after.setup).toEqual(before.setup);
		expect(after.options!.controls[0]!.value).toBe(0);
		await me.videos.resetVideoControls({ device: grabber });
		await watch(grabber, (m) => m.state?.options?.controls[0]?.value === 0);
	});

	it('refuse what makes no sense', async () => {
		const wrong = (how: Partial<VideoSetup>) =>
			refused(me.videos.configureVideo({ device: grabber, setup: { ...clone(VideoSetupSchema, tape), ...how } }), Code.InvalidArgument);
		await wrong({ width: 0 });
		await wrong({ shape: '1:1' });
		await wrong({ card: 'Other' });
		await wrong({ rate: NaN });
		await refused(me.videos.setVideoControl({ device: grabber, control: 1, value: 500 }), Code.InvalidArgument);
		await refused(me.videos.setVideoControl({ device: grabber, control: 99, value: 1 }), Code.NotFound);
		await refused(me.videos.setVideoControl({ device: grabber, control: 3, value: 5 }), Code.FailedPrecondition);
		await refused(me.videos.setVideoRule({ device: grabber }), Code.InvalidArgument);
	});
});

describe('media', () => {
	it('live pictures come one after the other', async () => {
		const end = new AbortController();
		const res = await me.get(`/media/live/${grabber}`, { signal: end.signal });
		expect(res.headers.get('content-type')).toBe('multipart/x-mixed-replace; boundary=picture');
		expect(res.headers.get('x-accel-buffering')).toBe('no');
		let text = '';
		for await (const part of res.body!) {
			text += Buffer.from(part).toString('latin1');
			if (text.split('--picture').length > 4) break;
		}
		end.abort();
		expect(text.startsWith('--picture\r\nContent-Type: image/jpeg\r\nContent-Length: ')).toBe(true);
		expect(text).toContain('\r\n\r\n\xff\xd8');
	});

	it('sound comes at its own speed', async () => {
		const end = new AbortController();
		const res = await me.get(`/media/sound/${grabber}`, { signal: end.signal });
		let size = 0;
		let loudest = 0;
		const start = performance.now();
		for await (const part of res.body!) {
			const b = Buffer.from(part);
			for (let i = 0; i + 1 < b.length; i += 2) loudest = Math.max(loudest, Math.abs(b.readInt16LE(i)));
			size += b.length;
			if (performance.now() - start > 1200) break;
		}
		end.abort();
		const seconds = size / (48_000 * 4);
		expect(seconds).toBeGreaterThan(0.8);
		expect(seconds).toBeLessThan(1.5);
		expect(loudest).toBeGreaterThan(7000);
	});

	it('a photo is a JPEG', async () => {
		const res = await me.get(`/media/photo/${grabber}`);
		expect(res.headers.get('content-type')).toBe('image/jpeg');
		const b = Buffer.from(await res.arrayBuffer());
		expect(b.subarray(0, 2).toString('hex')).toBe('ffd8');
	});
});

describe('a recording', () => {
	afterEach(async () => {
		const m = await watch(grabber);
		if (m.state!.recording) await me.videos.stopVideo({ id: m.state!.recording.id });
	});

	it('runs by itself and can be played and saved', async () => {
		const { video } = await me.videos.startVideo({ device: grabber, name: ' Birthday/1994 ' });
		const id = video!.id;
		expect(video).toMatchObject({ name: 'Birthday/1994', source: 'Video grabber (simulated)', state: VideoRecordingState.RUNNING });
		await refused(me.videos.startVideo({ device: grabber, name: 'x' }), Code.FailedPrecondition);
		await refused(me.videos.configureVideo({ device: grabber, setup: tape }), Code.FailedPrecondition);
		await refused(me.videos.deleteVideo({ id, version: 1n }), Code.FailedPrecondition);
		const m = await watch(grabber, (m) => Number(m.state?.recording?.size ?? 0) > 0);
		expect(m.devices.find((d) => d.id === grabber)!.recording).toBe(true);
		await new Promise((done) => setTimeout(done, 2000));

		const stopped = (await me.videos.stopVideo({ id })).video!;
		expect(stopped).toMatchObject({ state: VideoRecordingState.FINISHED, end: VideoEnd.BY_HAND });
		expect(Number(stopped.size)).toBeGreaterThan(10_000);
		expect((await me.videos.listVideos({})).videos[0]!.id).toBe(id);

		const all = await me.get(`/media/video/${id}`);
		expect(all.headers.get('content-type')).toBe('video/mp4');
		const file = Buffer.from(await all.arrayBuffer());
		expect(file.length).toBe(Number(stopped.size));
		expect(file.toString('latin1', 4, 8)).toBe('ftyp');
		const part = await me.get(`/media/video/${id}`, { headers: { Range: 'bytes=4-7' } });
		expect(part.status).toBe(206);
		expect(await part.text()).toBe('ftyp');
		const saved = await me.get(`/media/video/${id}?download`);
		expect(saved.headers.get('content-disposition')).toBe('attachment; filename=Birthday-1994.mp4');
		await saved.body!.cancel();

		const renamed = (await me.videos.renameVideo({ id, version: stopped.version, name: 'Party' })).video!;
		expect(renamed.name).toBe('Party');
		await refused(me.videos.deleteVideo({ id, version: stopped.version }), Code.Aborted);
		await me.videos.deleteVideo({ id, version: renamed.version });
		await refused(me.videos.getVideo({ id }), Code.NotFound);
		expect((await me.get(`/media/video/${id}`)).status).toBe(404);
	});

	it('stops when the tape is at its end', async () => {
		await me.videos.setVideoRule({
			device: grabber,
			rule: { changes: VideoChanges.NORMAL, still: durationFromMs(5000) }
		});
		const { video } = await me.videos.startVideo({ device: grabber, name: 'Whole tape' });
		const id = video!.id;
		// The picture moves for longer than that: it goes on.
		await new Promise((done) => setTimeout(done, 6500));
		expect((await me.videos.getVideo({ id })).video!.state).toBe(VideoRecordingState.RUNNING);
		await me.videos.stopVideo({ id });

		await configure(grabber, { ...clone(VideoSetupSchema, tape), input: 1 });
		const still = (await me.videos.startVideo({ device: grabber, name: 'Blue' })).video!.id;
		await watch(grabber, (m) => durationMs(m.state!.still!) > 2000 && !!m.state!.recording);
		await watch(grabber, (m) => !m.state!.recording);
		const over = (await me.videos.getVideo({ id: still })).video!;
		expect(over).toMatchObject({ state: VideoRecordingState.FINISHED, end: VideoEnd.STILL });
		const took = timestampDate(over.endedAt!).getTime() - timestampDate(over.startedAt!).getTime();
		expect(took).toBeGreaterThan(4500);
		expect(took).toBeLessThan(8000);
	});

	it('two devices record at the same time', async () => {
		await watch(camera);
		const a = (await me.videos.startVideo({ device: grabber, name: 'a' })).video!.id;
		const b = (await me.videos.startVideo({ device: camera, name: 'b' })).video!.id;
		await new Promise((done) => setTimeout(done, 1500));
		for (const id of [a, b]) {
			const { video } = await me.videos.stopVideo({ id });
			expect(video!.end).toBe(VideoEnd.BY_HAND);
			expect(Number(video!.size)).toBeGreaterThan(5_000);
		}
		const first = await me.videos.listVideos({ pageSize: 1 });
		const second = await me.videos.listVideos({ pageSize: 1, pageToken: first.nextPageToken });
		expect([first.videos[0]!.id, second.videos[0]!.id]).toEqual([b, a]);
	});
});

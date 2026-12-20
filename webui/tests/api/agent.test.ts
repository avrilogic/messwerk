// User story 1 of specs/003-agents-and-logic: agents use the instruments over
// MCP, with the same rule as people: reading is open, operating may need the
// password.
import { afterEach, describe, expect, it } from 'vitest';
import { Agent } from './agent.js';
import { Browser } from './client.js';

const password = 'correct horse';
const me = new Browser();
afterEach(() => me.gate.setPassword({}));
const agent = new Agent();

/** Width and height from the head of a PNG. */
const size = (png: Buffer) => [png.readUInt32BE(16), png.readUInt32BE(20)];

it('says who it is and what it can do', async () => {
	const hello = await agent.ask('initialize', {
		protocolVersion: '2025-06-18',
		capabilities: {},
		clientInfo: { name: 'test', version: '1' }
	});
	expect(hello.serverInfo.name).toBe('messwerk');
	expect(hello.instructions).toContain('ask the person');
	const { tools } = await agent.ask('tools/list');
	const reads = (name: string) => tools.find((t: any) => t.name === name)?.annotations.readOnlyHint;
	expect(reads('meter_read')).toBe(true);
	expect(reads('scope_set')).toBe(false);
	for (const t of tools) expect(t.inputSchema.type, t.name).toBe('object');
});

describe('the multimeter', () => {
	it('is switched and read', async () => {
		const set = await agent.use('meter_set', { function: 'volt_dc' });
		expect(set.data).toMatchObject({ function: 'volt_dc', auto_range: true });
		const { data } = await agent.use('meter_read', { seconds: 2 });
		expect(data.value).toBeTypeOf('number');
		expect(data.during.count).toBeGreaterThan(1);
		expect(data.during.min).toBeLessThanOrEqual(data.during.mean);
		expect(data.during.points).toHaveLength(data.during.count);
	});

	it('records', async () => {
		await agent.use('meter_set', { interval_s: 2 });
		expect((await agent.use('meter_set', { interval_s: 1e6 })).error).toContain('interval');
		const { data: started } = await agent.use('meter_record', { action: 'start', name: 'by an agent' });
		expect(started).toMatchObject({ state: 'running', interval_s: 2 });
		await agent.use('meter_read', { seconds: 1 });
		await agent.use('meter_record', { action: 'stop' });
		const { data } = await agent.use('meter_recordings', { id: started.id });
		expect(data).toMatchObject({ name: 'by an agent', state: 'finished' });
		expect(data.curve.count).toBeGreaterThan(0);
		expect((await agent.use('meter_record', { action: 'stop' })).error).toContain('no recording');
		await agent.use('meter_set', { interval_s: 0 });
	});

	it('refuses nonsense in plain words', async () => {
		expect((await agent.use('meter_set', { function: 'mood' })).error).toContain('cannot measure');
		expect((await agent.use('meter_read', { seconds: 900 })).error).toContain('0 to 60');
	});
});

describe('the oscilloscope', () => {
	it('shows a signal as numbers, picture and edges', async () => {
		const set = await agent.use('scope_set', {
			time_per_div_s: 0.0005,
			channels: [
				{ channel: 1, on: true, volts_per_div: 1, probe: 1, position: 0 },
				{ channel: 2, on: false }
			],
			trigger: { channel: 1, slope: 'rising', mode: 'normal', level: 1, position: 0.5 },
			run: 'run'
		});
		expect(set.data.settings).toMatchObject({ time_per_div_s: 0.0005, trigger: { mode: 'normal', level: 1 } });

		const { data, image } = await agent.use('scope_read', { edges: { channel: 1 }, points: 100 });
		expect(data.triggered).toBe(true);
		expect(data.measurements[0].frequency).toBeGreaterThan(990);
		expect(data.measurements[0].frequency).toBeLessThan(1010);
		expect(image!.type).toBe('image/png');
		expect(size(image!.bytes)).toEqual([800, 640]);
		// 1 kHz square: an edge every half millisecond, one of them close to the trigger.
		expect(data.edges.at_s.length).toBeGreaterThan(8);
		expect(Math.min(...data.edges.at_s.map(Math.abs))).toBeLessThan(2e-6);
		expect(data.edges.at_s[3] - data.edges.at_s[2]).toBeCloseTo(0.0005, 4);
		expect(data.curves[0].low.length).toBeLessThanOrEqual(100);
	});

	it('catches one event and keeps it', async () => {
		await agent.use('scope_set', { trigger: { channel: 1, level: 1, mode: 'normal' }, run: 'single' });
		const { data, image } = await agent.use('scope_read', { picture: false });
		expect(data.doing).toBe('stopped');
		expect(image).toBeUndefined();
		const again = await agent.use('scope_read', { picture: false, edges: { channel: 2 } });
		expect(again.error).toContain('switch it on');
	});

	it('says why nothing comes', async () => {
		await agent.use('scope_set', { trigger: { channel: 1, level: 3.5, mode: 'normal' }, run: 'single' });
		expect((await agent.use('scope_read', { wait_s: 1 })).error).toContain('no trigger');
		await agent.use('scope_set', { trigger: { level: 1 }, run: 'run' });
		expect((await agent.use('scope_set', { time_per_div_s: 0.0007 })).error).not.toBe('');
	});
});

describe('the logic analyzer', () => {
	it('records and decodes what it has seen', async () => {
		const { data } = await agent.use('logic_capture', {
			channels: [0, 1, 2, 3, 4, 5, 6],
			samples_per_s: 8e6,
			length_s: 0.04,
			trigger: { channel: 3, edge: 'falling' },
			before: 0.5
		});
		expect(data).toMatchObject({ doing: 'nothing', capture: { triggered: true, samples_per_s: 8e6 } });
		expect(data.capture.active.map((c: any) => c.channel)).toEqual([0, 1, 2, 3, 4, 5, 6]);

		const uart = await agent.use('logic_decode', { protocol: 'uart', data: 2 });
		expect(uart.data.baud).toBe(115200);
		expect(uart.data.lines.join()).toContain('3.284 V');
		const i2c = await agent.use('logic_decode', { protocol: 'i2c', clock: 0, data: 1 });
		expect(i2c.data.lines.join('\n')).toContain('write 3C: 00 AF');
		expect(i2c.data.lines.join('\n')).toContain('write 21: nobody answers');
		const spi = await agent.use('logic_decode', { protocol: 'spi', clock: 4, mosi: 5, miso: 6, select: 3, from_s: 0, most: 1 });
		expect(spi.data.lines).toHaveLength(1);
		expect(spi.data.lines[0]).toContain('mosi 9F 00 00 00  miso FF EF 40 18');

		const read = await agent.use('logic_read', { channel: 3, from_s: 0, most: 2 });
		expect(read.data.edges).toMatchObject({ first_rises: false, more: true });
		expect(Number(read.data.edges.at_s[0])).toBe(0);
	});

	it('refuses nonsense in plain words', async () => {
		expect((await agent.use('logic_capture', { channels: [16] })).error).toContain('0 to 15');
		expect((await agent.use('logic_capture', { samples_per_s: 24e6, length_s: 60 })).error).toContain('too long');
		expect((await agent.use('logic_decode', { protocol: 'spi', mosi: 5 })).error).toContain('"clock"');
		expect((await agent.use('logic_decode', { protocol: 'morse' })).error).toContain('uart, i2c or spi');
	});
});

describe('the video devices', () => {
	it('are listed, looked through and set', async () => {
		const { data } = await agent.use('video_devices', { device: 'demo-camera' });
		expect(data.devices.map((d: any) => d.id)).toContain('demo-grabber');
		expect(data.device.formats.length).toBeGreaterThan(0);
		expect((await agent.use('video_photo')).error).toContain('demo-camera');

		const photo = await agent.use('video_photo', { device: 'demo-camera', width: 200 });
		expect(photo.data.width).toBe(200);
		expect(photo.image!.bytes.subarray(0, 2)).toEqual(Buffer.from([0xff, 0xd8]));

		const name = data.device.controls[0].name;
		const value = data.device.controls[0].min;
		const set = await agent.use('video_set', {
			device: 'demo-camera',
			controls: [{ name, value }],
			stop_rule: { still_s: 30, changes: 'large' }
		});
		expect(set.data.controls[0]).toMatchObject({ name, value });
		expect(set.data.stop_rule).toEqual({ still_s: 30, changes: 'large' });
		await me.videos.resetVideoControls({ device: 'demo-camera' });
	});

	it('are recorded', async () => {
		const { data } = await agent.use('video_record', { device: 'demo-camera', action: 'start', name: 'agent' });
		expect(data.state).toBe('running');
		await new Promise((done) => setTimeout(done, 1500));
		await agent.use('video_record', { device: 'demo-camera', action: 'stop' });
		await expect
			.poll(async () => (await agent.use('video_recordings')).data.recordings[0].state, { timeout: 10_000 })
			.toBe('finished');
		expect((await me.get(data.path)).status).toBe(200);
	});
});

it('needs the password for operating, if there is one', async () => {
	await me.gate.setPassword({ password });
	expect((await agent.use('meter_read')).error).toBe('');
	expect((await agent.use('video_photo', { device: 'demo-camera' })).error).toBe('');
	expect((await agent.use('scope_set', { run: 'run' })).error).toContain('needs its password');
	expect((await agent.use('meter_set', { function: 'ohm' })).error).toContain('needs its password');

	const wrong = await new Agent('wrong').request('tools/list');
	expect(wrong.status).toBe(401);
	expect((await new Agent(password).use('scope_set', { run: 'run' })).error).toBe('');
});

it('a page of another site cannot speak to it', async () => {
	const res = await me.get('/mcp', {
		method: 'POST',
		headers: { Origin: 'https://elsewhere.example', 'Sec-Fetch-Site': 'cross-site', 'Content-Type': 'application/json' },
		body: '{}'
	});
	expect(res.status).toBe(403);
});

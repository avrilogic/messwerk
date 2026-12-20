// User story 2 of specs/003-agents-and-logic, with the simulated logic
// analyzer: I²C on channels 0 and 1, a UART on 2, SPI on 3 to 6, 1 kHz on 7.
import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { Code } from '@connectrpc/connect';
import { afterEach, describe, expect, it } from 'vitest';
import { DeviceState } from '../../src/lib/gen/messwerk/v1/device_pb.js';
import {
	LogicDoing,
	LogicEdge,
	LogicSettingsSchema,
	type LogicCapture,
	type WatchLogicResponse
} from '../../src/lib/gen/messwerk/v1/logic_pb.js';
import { Browser, refused, seen } from './client.js';

const me = new Browser();
afterEach(() => me.logic.stopLogic({}));

const settings = (more: MessageInitShape<typeof LogicSettingsSchema> = {}) =>
	create(LogicSettingsSchema, { channels: 0xff, rate: 4_000_000, lengthUs: 40_000n, ...more });
const watch = (fits: (m: WatchLogicResponse) => boolean) => seen((signal) => me.logic.watchLogic({}, { signal }), fits);

/** Records and returns the new capture. */
async function capture(more?: MessageInitShape<typeof LogicSettingsSchema>): Promise<LogicCapture> {
	const before = (await watch(() => true)).capture?.number ?? 0;
	await me.logic.captureLogic({ settings: settings(more) });
	return (await watch((m) => !!m.capture && m.capture.number > before)).capture!;
}

it('says at first what can be chosen', async () => {
	const m = await watch(() => true);
	expect(m).toMatchObject({ state: DeviceState.READY, doing: LogicDoing.NOTHING });
	expect(m.rates).toContain(24_000_000);
	expect(m.mostSamples).toBeGreaterThan(1_000_000);
});

describe('a capture', () => {
	it('is taken at once and summed up', async () => {
		const c = await capture();
		expect(c).toMatchObject({ samples: 160_000, cut: false });
		expect(c.trigger).toBeUndefined();
		expect(c.activity).toHaveLength(8);
		// 1 kHz at 4 MS/s
		expect(c.activity[7]!.period).toBe(4000);
	});

	it('starts with an edge and keeps what was before', async () => {
		const c = await capture({ trigger: { edge: LogicEdge.FALLING, channel: 3 }, before: 0.1 });
		expect(c.trigger).toBe(16_000);
		const { low, high } = await me.logic.getLogicWaves({ capture: c.number, from: 15_999, to: 16_001, columns: 2 });
		expect([high[0]! & 8, low[2]! & 8]).toEqual([8, 8]);
	});

	it('is stopped, and what is there stays', async () => {
		await me.logic.captureLogic({ settings: settings({ rate: 1_000_000, lengthUs: 10_000_000n }) });
		const running = await watch((m) => m.doing === LogicDoing.TAKING && m.taken > 0.03);
		await refused(me.logic.captureLogic({ settings: settings() }), Code.FailedPrecondition);
		await me.logic.stopLogic({});
		const m = await watch((m) => m.doing === LogicDoing.NOTHING);
		expect(m.capture!.number).not.toBe(running.capture?.number);
		expect(m.capture!.samples).toBeLessThan(10_000_000);
	});

	it('must be possible', async () => {
		await refused(me.logic.captureLogic({ settings: settings({ channels: 0 }) }), Code.InvalidArgument);
		await refused(me.logic.captureLogic({ settings: settings({ channels: 0x1ff, rate: 24_000_000 }) }), Code.InvalidArgument);
		await refused(me.logic.captureLogic({ settings: settings({ lengthUs: 60_000_000n }) }), Code.InvalidArgument);
		await refused(me.logic.captureLogic({ settings: settings({ trigger: { edge: LogicEdge.RISING, channel: 9 } }) }), Code.InvalidArgument);
	});
});

describe('the picture and the file', () => {
	it('show what happened on every channel', async () => {
		const c = await capture();
		const w = await me.logic.getLogicWaves({ capture: c.number, from: 0, to: c.samples, columns: 300 });
		expect([w.low.length, w.high.length]).toEqual([600, 600]);
		// The square changes every half millisecond, 80 times in all.
		const both = Array.from({ length: 300 }, (_, i) => (w.low[2 * i]! & w.high[2 * i]! & 0x80 ? 1 : 0));
		expect(both.reduce<number>((a, b) => a + b, 0)).toBeGreaterThan(50);
		await refused(me.logic.getLogicWaves({ capture: c.number, from: 0, to: c.samples + 1, columns: 4 }), Code.InvalidArgument);
		await refused(me.logic.getLogicWaves({ capture: c.number + 1, from: 0, to: 10, columns: 4 }), Code.NotFound);
	});

	it('come as a file for other programs', async () => {
		const c = await capture({ channels: 0b11 });
		const res = await me.get(`/media/logic/${c.number}.vcd`);
		expect(res.headers.get('content-disposition')).toContain('.vcd"');
		const text = await res.text();
		expect(text).toContain('$var wire 1 " D1 $end');
		expect(text).not.toContain('D2');
		expect(text.trimEnd().split('\n').at(-1)).toBe('#40000000');
		expect((await me.get(`/media/logic/${c.number + 1}.vcd`)).status).toBe(404);
		expect((await me.get('/media/logic/1.txt')).status).toBe(404);
	});
});

describe('decoding', () => {
	const text = (words: { value: number }[]) => String.fromCharCode(...words.map((w) => w.value));

	it('reads UART, I²C and SPI', async () => {
		const { number } = await capture({ rate: 8_000_000 });
		const uart = await me.logic.getLogicDecoding({
			capture: number,
			protocol: { case: 'uart', value: { channel: 2, bits: 8 } }
		});
		expect(uart.baud).toBe(115200);
		expect(uart.messages.map((m) => text(m.words))).toContain('messwerk: 3.284 V\r\n');

		const i2c = await me.logic.getLogicDecoding({
			capture: number,
			protocol: { case: 'i2c', value: { clock: 0, data: 1 } }
		});
		expect(i2c.messages.some((m) => m.repeated && text(m.words.slice(1)) === 'messwerk')).toBe(true);
		expect(i2c.messages.some((m) => m.words[0]!.value === 0x42 && m.words[0]!.refused)).toBe(true);

		const spi = await me.logic.getLogicDecoding({
			capture: number,
			protocol: { case: 'spi', value: { clock: 4, out: 5, in: 6, select: 3, bits: 8 } }
		});
		const read = spi.messages.find((m) => m.words[0]!.value === 3)!;
		expect(text(read.wordsIn.slice(4))).toBe('boot');
	});

	it('says what it needs', async () => {
		const { number } = await capture({ channels: 0b111 });
		const ask = (protocol: Parameters<typeof me.logic.getLogicDecoding>[0]['protocol']) =>
			me.logic.getLogicDecoding({ capture: number, protocol });
		await refused(ask(undefined), Code.InvalidArgument);
		await refused(ask({ case: 'i2c', value: { clock: 1, data: 1 } }), Code.InvalidArgument);
		expect(await refused(ask({ case: 'uart', value: { channel: 7, bits: 8 } }), Code.FailedPrecondition)).toContain(
			'not recorded'
		);
	});
});

it('is for everybody to see, but needs the password to record', async () => {
	await me.gate.setPassword({ password: 'correct horse' });
	try {
		const guest = new Browser();
		await refused(guest.logic.captureLogic({ settings: settings() }), Code.Unauthenticated);
		await refused(guest.logic.stopLogic({}), Code.Unauthenticated);
		expect((await seen((signal) => guest.logic.watchLogic({}, { signal }), () => true)).state).toBe(DeviceState.READY);
	} finally {
		await me.gate.setPassword({});
	}
});

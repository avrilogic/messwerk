// The schemas of the forms against the backend: neither may refuse what the
// other takes, or somebody gets stuck or sees an error too late.
import { Code, ConnectError } from '@connectrpc/connect';
import { safeParse, type GenericSchema } from 'valibot';
import { describe, expect, it } from 'vitest';
import { newPassword } from '../../src/lib/access/schema.js';
import { recordingName } from '../../src/lib/recordings/schema.js';
import { Browser, seen } from './client.js';

async function bothSay<T>(schema: GenericSchema<T>, values: T, call: (values: T) => Promise<unknown>) {
	const backend = await call(values).then(
		() => true,
		(err) => {
			// Any other refusal would compare something else.
			expect(Code[ConnectError.from(err).code]).toBe(Code[Code.InvalidArgument]);
			return false;
		}
	);
	expect({ form: safeParse(schema, values).success }).toEqual({ form: backend });
	return backend;
}

const me = new Browser();

describe('the form and the backend agree about', () => {
	it.each([
		[7, false],
		[8, true],
		[200, true],
		[201, false]
	])('a new password of %i characters', async (length, fine) => {
		try {
			expect(await bothSay(newPassword, { password: 'x'.repeat(length) }, (v) => me.gate.setPassword(v))).toBe(fine);
		} finally {
			await me.gate.setPassword({});
		}
	});

	const names = [
		['of 120 characters', 'n'.repeat(120), true],
		['of 121', 'n'.repeat(121), false],
		['of blanks', '  ', false]
	] as const;

	it.each(names)('the name of a recording %s', async (_, name, fine) => {
		const start = async (v: { name: string }) => {
			const { recording } = await me.meters.startRecording(v);
			await me.meters.stopRecording({ id: recording!.id });
		};
		// The simulated meter needs a moment for its first reading.
		await seen((signal) => me.meters.watchMeter({}, { signal }), (m) => !!m.reading);
		expect(await bothSay(recordingName, { name }, start)).toBe(fine);
	});

	it.each(names)('the name of a video %s', async (_, name, fine) => {
		const device = 'demo-camera';
		const start = async (v: { name: string }) => {
			const { video } = await me.videos.startVideo({ device, ...v });
			await me.videos.stopVideo({ id: video!.id });
		};
		await seen((signal) => me.videos.watchVideo({ device }, { signal }), (m) => !!m.state?.live);
		expect(await bothSay(recordingName, { name }, start)).toBe(fine);
	});
});

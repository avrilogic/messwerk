import { Code, ConnectError, createClient } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { expect, inject } from 'vitest';
import { AccessService } from '../../src/lib/gen/messwerk/v1/access_pb.js';
import { BenchService } from '../../src/lib/gen/messwerk/v1/bench_pb.js';
import { LogicService } from '../../src/lib/gen/messwerk/v1/logic_pb.js';
import { MeterService } from '../../src/lib/gen/messwerk/v1/meter_pb.js';
import { ScopeService } from '../../src/lib/gen/messwerk/v1/scope_pb.js';
import { VideoService } from '../../src/lib/gen/messwerk/v1/video_pb.js';

/** A browser of its own: the services share one cookie jar. */
export class Browser {
	cookie = '';
	/** The Set-Cookie header of the last answer that had one. */
	setCookie = '';
	/** Headers a browser would add. */
	headers: Record<string, string> = {};

	private transport = createConnectTransport({
		baseUrl: inject('url'),
		fetch: async (input, init) => {
			const headers = new Headers(init?.headers);
			if (this.cookie) headers.set('Cookie', this.cookie);
			for (const [k, v] of Object.entries(this.headers)) headers.set(k, v);
			const res = await fetch(input, { ...init, headers });
			const set = res.headers.get('set-cookie');
			if (set) {
				this.setCookie = set;
				this.cookie = set.split(';')[0]!;
			}
			return res;
		}
	});
	gate = createClient(AccessService, this.transport);
	benches = createClient(BenchService, this.transport);
	meters = createClient(MeterService, this.transport);
	scopes = createClient(ScopeService, this.transport);
	logic = createClient(LogicService, this.transport);
	videos = createClient(VideoService, this.transport);

	/** What a browser fetches by address. */
	get = (path: string, init?: RequestInit) => fetch(inject('url') + path, init);
}

/** Expects a call to fail with this code and returns the message. */
export async function refused(call: Promise<unknown>, code: Code): Promise<string> {
	const err = await call.then(
		() => undefined,
		(e) => ConnectError.from(e)
	);
	expect(err && Code[err.code], err?.message ?? 'the call went through').toBe(Code[code]);
	return err!.rawMessage;
}

/** Reads a stream until a message fits, and returns that one. */
export async function seen<T>(open: (signal: AbortSignal) => AsyncIterable<T>, fits: (m: T) => boolean): Promise<T> {
	const end = new AbortController();
	const limit = setTimeout(() => end.abort(new Error('nothing that fits within 15 seconds')), 15_000);
	try {
		for await (const m of open(end.signal)) if (fits(m)) return m;
		throw new Error('the stream ended before something fitted');
	} finally {
		clearTimeout(limit);
		end.abort();
	}
}

// The only place that makes clients. Pages import them from here.
import { Code, ConnectError, createClient, type Interceptor } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { access } from './access/access.svelte.js';
import { AccessService } from './gen/messwerk/v1/access_pb.js';
import { BenchService } from './gen/messwerk/v1/bench_pb.js';
import { LogicService } from './gen/messwerk/v1/logic_pb.js';
import { MeterService } from './gen/messwerk/v1/meter_pb.js';
import { ScopeService } from './gen/messwerk/v1/scope_pb.js';
import { VideoService } from './gen/messwerk/v1/video_pb.js';

// Somebody set a password meanwhile, or the session is over: ask for it.
const askForPassword: Interceptor = (next) => async (req) => {
	try {
		return await next(req);
	} catch (err) {
		if (ConnectError.from(err).code === Code.Unauthenticated) access.refused();
		throw err;
	}
};

const options = {
	baseUrl: typeof location === 'undefined' ? 'http://localhost' : location.origin,
	interceptors: [askForPassword]
};
const transport = createConnectTransport(options);
// Curves are numbers by the thousand; as JSON they would be four times as long.
const binary = createConnectTransport({ ...options, useBinaryFormat: true });

/** Who may operate. */
export const gate = createClient(AccessService, transport);
export const benches = createClient(BenchService, transport);
export const meters = createClient(MeterService, binary);
export const scopes = createClient(ScopeService, binary);
export const analyzers = createClient(LogicService, binary);
export const videos = createClient(VideoService, transport);

/** The message of a failed call, for a toast or an alert. */
export function errorText(err: unknown): string {
	const e = ConnectError.from(err);
	// The browser's own words for "no connection" help nobody.
	if (e.cause instanceof TypeError) return 'The server cannot be reached.';
	return e.rawMessage || 'Something went wrong.';
}

/** Whether somebody else changed the thing in the meantime. */
export function isStale(err: unknown): boolean {
	return ConnectError.from(err).code === Code.Aborted;
}

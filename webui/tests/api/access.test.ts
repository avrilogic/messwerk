// User story 1 of specs/002-files-and-video: watching is open, operating may
// need a password.
import { Code } from '@connectrpc/connect';
import { afterEach, describe, expect, it } from 'vitest';
import { ScopeRun } from '../../src/lib/gen/messwerk/v1/scope_pb.js';
import { Browser, refused, seen } from './client.js';

const password = 'correct horse';
const me = new Browser();
afterEach(() => me.gate.setPassword({}));

const run = (b: Browser) => b.scopes.runScope({ run: ScopeRun.RUN });

it('without a password everybody may do everything', async () => {
	const b = new Browser();
	expect(await b.gate.getAccess({})).toMatchObject({ passwordSet: false, mayOperate: true, demo: true });
	await run(b);
	await refused(b.gate.signIn({ password }), Code.FailedPrecondition);
	expect(b.cookie).toBe('');
});

describe('with a password', () => {
	it('others may only watch, until they enter it', async () => {
		await me.gate.setPassword({ password });
		await run(me); // whoever set it goes on

		const other = new Browser();
		expect(await other.gate.getAccess({})).toMatchObject({ passwordSet: true, mayOperate: false });
		await seen((signal) => other.scopes.watchScope({}, { signal }), (m) => !!m.frame);
		await seen((signal) => other.meters.watchMeter({}, { signal }), (m) => !!m.reading);
		await other.videos.listVideos({});
		await refused(run(other), Code.Unauthenticated);
		await refused(other.meters.startRecording({ name: 'x' }), Code.Unauthenticated);
		await refused(other.videos.deleteVideo({}), Code.Unauthenticated);
		await refused(other.gate.setPassword({}), Code.Unauthenticated);

		await refused(other.gate.signIn({ password: 'wrong' }), Code.InvalidArgument);
		await other.gate.signIn({ password });
		expect(other.setCookie).toMatch(/HttpOnly/);
		expect(other.setCookie).toMatch(/SameSite=(Lax|Strict)/);
		expect(other.setCookie).not.toMatch(/Secure/); // it runs without HTTPS
		expect(await other.gate.getAccess({})).toMatchObject({ mayOperate: true });
		await run(other);

		await other.gate.signOut({});
		await refused(run(other), Code.Unauthenticated);
	});

	it('a new one ends the sessions of the others', async () => {
		await me.gate.setPassword({ password });
		const other = new Browser();
		await other.gate.signIn({ password });
		await me.gate.setPassword({ password: password + '2' });
		await refused(run(other), Code.Unauthenticated);
		await refused(other.gate.signIn({ password }), Code.InvalidArgument);
		await run(me);
	});

	it('removing it opens the bench again', async () => {
		await me.gate.setPassword({ password });
		await me.gate.setPassword({});
		await run(new Browser());
	});
});

it('a page of another site cannot operate', async () => {
	const b = new Browser();
	b.headers = { Origin: 'https://elsewhere.example', 'Sec-Fetch-Site': 'cross-site' };
	await refused(run(b), Code.PermissionDenied);
	const res = await b.get('/media/photo/demo-camera');
	expect(res.headers.get('cross-origin-resource-policy')).toBe('same-origin');
});

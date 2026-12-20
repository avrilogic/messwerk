// Starts a backend with simulated devices for the contract tests.
//
//   MESSWERK_BIN      command that runs the backend, e.g. ../backend/bin/messwerk
//   MESSWERK_FFMPEG   the ffmpeg to use; the one in the PATH otherwise
import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { TestProject } from 'vitest/node';

declare module 'vitest' {
	export interface ProvidedContext {
		url: string;
	}
}

async function freePort(): Promise<number> {
	const server = createServer();
	await new Promise<void>((done) => server.listen(0, '127.0.0.1', done));
	const { port } = server.address() as AddressInfo;
	await new Promise((done) => server.close(done));
	return port;
}

async function ready(url: string, backend: ChildProcess) {
	for (let i = 0; i < 100; i++) {
		if (backend.exitCode !== null) throw new Error(`the backend stopped with code ${backend.exitCode}`);
		const up = await fetch(url + '/readyz').then(
			(r) => r.ok,
			() => false
		);
		if (up) return;
		await new Promise((done) => setTimeout(done, 100));
	}
	throw new Error('the backend did not become ready within 10 seconds');
}

export default async function setup(project: TestProject) {
	const [bin, ...args] = (process.env.MESSWERK_BIN ?? '').split(' ').filter(Boolean);
	if (!bin) throw new Error('set MESSWERK_BIN to the command that runs the backend');
	const port = await freePort();
	const data = await mkdtemp(join(tmpdir(), 'messwerk-test-'));
	const env = {
		...process.env,
		MESSWERK_DATA: data,
		MESSWERK_ADDR: `127.0.0.1:${port}`,
		// No instruments hang on the computer that runs the tests.
		MESSWERK_DEMO: 'true'
	};
	const backend = spawn(bin, [...args, 'serve'], { env, stdio: ['ignore', 'inherit', 'inherit'] });
	const over = new Promise((done) => backend.once('exit', done));
	const end = async () => {
		backend.kill();
		await over;
		await rm(data, { recursive: true, force: true, maxRetries: 5 });
	};
	const url = `http://127.0.0.1:${port}`;
	try {
		await ready(url, backend);
	} catch (err) {
		await end();
		throw err;
	}
	project.provide('url', url);
	return end;
}

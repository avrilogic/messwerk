// Drives a Chrome or Edge without a window, over the protocol of its developer
// tools. Enough for pictures of the pages; needs nothing but Node.
import { spawn } from 'node:child_process';
import { existsSync } from 'node:fs';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';

const programs = [
	process.env.CHROME,
	'/usr/bin/google-chrome',
	'/usr/bin/chromium',
	'/usr/bin/chromium-browser',
	'/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
	'C:/Program Files/Google/Chrome/Application/chrome.exe',
	'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'
];

export async function open() {
	const program = programs.find((p) => p && existsSync(p));
	if (!program) throw new Error('no browser found; name one in CHROME');
	const profile = await mkdtemp(join(tmpdir(), 'messwerk-browser-'));
	const child = spawn(
		program,
		['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profile}`, '--no-first-run', '--hide-scrollbars', '--lang=en-GB', 'about:blank'],
		{ stdio: 'ignore' }
	);
	const gone = new Promise((r) => child.once('exit', r));

	let port;
	for (let i = 0; !port; i++) {
		if (i > 100) throw new Error(`${program} does not start`);
		await sleep(100);
		port = (await readFile(join(profile, 'DevToolsActivePort'), 'utf8').catch(() => '')).split('\n')[0];
	}
	const pages = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
	const socket = new WebSocket(pages.find((p) => p.type === 'page').webSocketDebuggerUrl);
	await new Promise((ok, fail) => ((socket.onopen = ok), (socket.onerror = fail)));

	let last = 0;
	const waiting = new Map();
	socket.onmessage = ({ data }) => {
		const m = JSON.parse(data);
		const w = waiting.get(m.id);
		waiting.delete(m.id);
		if (m.error) w?.fail(new Error(m.error.message));
		else w?.ok(m.result);
	};
	const send = (method, params = {}) =>
		new Promise((ok, fail) => {
			waiting.set(++last, { ok, fail });
			socket.send(JSON.stringify({ id: last, method, params }));
		});

	const page = {
		send,
		sleep,
		async size(width, height, scale = 2) {
			const mobile = width < 768;
			await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile });
			await send('Emulation.setTouchEmulationEnabled', { enabled: mobile, maxTouchPoints: 5 });
		},
		async eval(expression) {
			const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
			if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text);
			return r.result.value;
		},
		/** Waits until an expression is true in the page. */
		async until(expression, seconds = 20) {
			for (let i = 0; i < seconds * 10; i++) {
				if (await page.eval(`!!(${expression})`)) return;
				await sleep(100);
			}
			throw new Error(`never true: ${expression}`);
		},
		async goto(url) {
			await send('Page.navigate', { url });
			await page.until(`document.readyState === 'complete' && document.querySelector('main')`);
		},
		/** The middle of the first visible element that fits and has the text. */
		async find(selector, text = '') {
			const found = `[...document.querySelectorAll(${JSON.stringify(selector)})].find((e) => e.offsetParent && e.textContent.includes(${JSON.stringify(text)}))`;
			await page.until(found);
			return page.eval(`(() => { const b = ${found}.getBoundingClientRect(); return { x: b.x + b.width / 2, y: b.y + b.height / 2 }; })()`);
		},
		async click(selector, text) {
			const at = { ...(await page.find(selector, text)), button: 'left', clickCount: 1 };
			await send('Input.dispatchMouseEvent', { type: 'mousePressed', ...at });
			await send('Input.dispatchMouseEvent', { type: 'mouseReleased', ...at });
			await sleep(300);
		},
		async tap(selector, text) {
			await send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [await page.find(selector, text)] });
			await send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
			await sleep(300);
		},
		async picture() {
			const { data } = await send('Page.captureScreenshot', { format: 'png' });
			return Buffer.from(data, 'base64');
		},
		async close() {
			await send('Browser.close').catch(() => {});
			await Promise.race([gone, sleep(5000)]);
			child.kill();
			await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 }).catch(() => {});
		}
	};
	await send('Page.enable');
	await send('Emulation.setLocaleOverride', { locale: 'en-GB' });
	return page;
}

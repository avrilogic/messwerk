// Takes the pictures of the README from the simulated instruments, into
// docu/images. Start both first (docu/development.md), best with an empty
// MESSWERK_DATA:
//
//   node scripts/screenshots.mjs [http://localhost:5173]
//
// Needs Chrome or Edge; CHROME names one that is not found by itself.
import { mkdir, writeFile } from 'node:fs/promises';
import { open } from './browser.mjs';

const base = process.argv[2] ?? 'http://localhost:5173';
const folder = new URL('../docu/images/', import.meta.url);
const desktop = [1280, 800, 1.5];
const phone = [390, 844, 2];

async function call(method, body = {}) {
	const res = await fetch(`${base}/messwerk.v1.${method}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});
	if (!res.ok) throw new Error(`${method}: ${await res.text()}`);
	return res.json();
}

await mkdir(folder, { recursive: true });
const page = await open();
async function picture(name) {
	// No ring around what was pressed last, and time for everything to settle.
	await page.eval(`document.activeElement?.blur()`);
	await page.sleep(800);
	await writeFile(new URL(`${name}.png`, folder), await page.picture());
	console.log(name);
}

try {
	const started = Date.now();
	await call('MeterService/SetMeterInterval', { seconds: 0 });

	for (const [kind, size] of Object.entries({ desktop, phone })) {
		await page.size(...size);

		await page.goto(`${base}/`);
		await page.until(`document.querySelector('main').textContent.includes('Triggered')`);
		await page.click('button', 'CH2');
		if (await page.eval(`!!document.querySelector('button[aria-label="Channel: Off"]')`)) {
			await page.click('button[aria-label="Channel: Off"]');
			await page.click('button', 'Auto');
			await page.sleep(3000);
		}
		await picture(`scope-${kind}`);

		await page.goto(`${base}/logic`);
		await page.click('button', 'I²C');
		await page.click('button', 'Capture');
		await page.until(`document.querySelector('main').textContent.includes('Captured')`);
		await page.click('button', '50 read');
		await picture(`logic-${kind}`);

		await page.goto(`${base}/video?device=demo-camera`);
		await page.sleep(2500);
		await picture(`video-${kind}`);
	}

	// By now there is a curve to see.
	await page.sleep(Math.max(0, started + 130_000 - Date.now()));
	for (const [kind, size] of Object.entries({ desktop, phone })) {
		await page.size(...size);
		await page.goto(`${base}/meter`);
		await page.click('button', 'Interval');
		await picture(`meter-${kind}`);
	}
} finally {
	await page.close();
}

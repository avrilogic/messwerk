import { readFileSync } from 'node:fs';
import { expect, it } from 'vitest';

// Reads look.css and checks the contrast of every text (WCAG AA: 4.5).
const css = readFileSync('src/look.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const colours = Object.fromEntries([...css.matchAll(/--([\w-]+):\s*([^;]+);/g)].map((m) => [m[1]!, m[2]!]));

function luminance(name: string): number {
	const value = colours[name] ?? '';
	const ref = value.match(/^var\(--([\w-]+)\)$/);
	if (ref) return luminance(ref[1]!);
	if (!/^#[0-9a-f]{6}$/.test(value)) throw new Error(`--${name}: "${value}" is not #rrggbb`);
	const [r, g, b] = [1, 3, 5].map((i) => {
		const c = parseInt(value.slice(i, i + 2), 16) / 255;
		return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
	});
	return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}
function contrast(a: string, b: string): number {
	const [x, y] = [luminance(a), luminance(b)];
	return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

const grounds = ['screen', 'strip', 'background', 'card', 'key'];
const texts = ['foreground', 'muted-foreground', 'ch1', 'ch2', 'trigger', 'go', 'stop', 'info', 'warning'];
const pairs: [text: string, ground: string][] = [
	...texts.flatMap((t) => grounds.map((g): [string, string] => [t, g])),
	...['primary', 'go', 'stop', 'ch1', 'ch2', 'trigger', 'info'].map((g): [string, string] => ['primary-foreground', g]),
	['popover-foreground', 'popover'],
	['secondary-foreground', 'secondary'],
	['accent-foreground', 'accent'],
	['muted-foreground', 'muted']
];

it('every text can be read', () => {
	const weak = pairs.map(([t, g]) => ({ pair: `${t} on ${g}`, ratio: contrast(t, g) })).filter((c) => c.ratio < 4.5);
	expect(weak).toEqual([]);
});

it('the edge of a field can be seen', () => {
	// 3 is what WCAG asks for what is no text.
	for (const ground of ['strip', 'background']) expect(contrast('ring', ground)).toBeGreaterThan(3);
});

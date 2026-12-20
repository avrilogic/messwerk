// Numbers with units, the way an instrument writes them. Pure.

const prefixes = [
	[1e6, 'M'],
	[1e3, 'k'],
	[1, ''],
	[1e-3, 'm'],
	[1e-6, 'µ'],
	[1e-9, 'n']
] as const;

/** Units that never get a prefix. */
const bare = new Set(['°C', '%']);

/** The prefix under which the value has one to three digits before the point. */
export function prefixOf(value: number, unit: string): readonly [factor: number, prefix: string] {
	if (bare.has(unit) || !Number.isFinite(value) || value === 0) return [1, ''];
	const size = Math.abs(value) * (1 + 1e-9);
	return prefixes.find(([factor]) => size >= factor) ?? prefixes.at(-1)!;
}

/** "51.8 mV": a value with as many digits as given. */
export function si(value: number, unit: string, digits = 3): string {
	if (Number.isNaN(value)) return '–';
	let [factor, prefix] = prefixOf(value, unit);
	// 999.96 would become "1000": take the next prefix then.
	if (!bare.has(unit)) [factor, prefix] = prefixOf(Number(value.toPrecision(digits)), unit);
	const n = value / factor;
	const whole = n === 0 ? 1 : Math.floor(Math.log10(Math.abs(n)) + 1e-9) + 1;
	const text = n.toFixed(Math.max(0, Math.min(digits - Math.max(whole, 1), digits)));
	return `${Number(text) === 0 ? text.replace('-', '') : text} ${prefix}${unit}`;
}

/** "500 µs": a round value without needless zeros. */
export function round(value: number, unit: string): string {
	const [factor, prefix] = prefixOf(value, unit);
	return `${Number((value / factor).toPrecision(6))} ${prefix}${unit}`;
}

/** Without the digits that mean nothing: the nearest multiple of a step. */
export const toStep = (value: number, step: number) => Math.round(value / step) * step;

/** Round values between low and high, about as many as wanted. */
export function ticks(low: number, high: number, wanted: number): number[] {
	const span = high - low;
	if (!(span > 0) || !Number.isFinite(span)) return [];
	const rough = span / Math.max(wanted, 1);
	const power = 10 ** Math.floor(Math.log10(rough));
	const step = [1, 2, 5, 10].map((m) => m * power).find((s) => s >= rough * 0.999)!;
	const list: number[] = [];
	for (let i = Math.ceil(low / step - 1e-9); i * step <= high + step * 1e-9; i++) list.push(i * step);
	return list;
}

/** "1:02:03": how long something takes. */
export function duration(seconds: number): string {
	const s = Math.max(0, Math.floor(seconds));
	const two = (n: number) => String(n).padStart(2, '0');
	const rest = `${two(Math.floor(s / 60) % 60)}:${two(s % 60)}`;
	return s >= 3600 ? `${Math.floor(s / 3600)}:${rest}` : rest;
}

/** "1.2 GB": the size of a file or of what is left on a disk. */
export function bytes(n: number): string {
	if (n < 1000) return `${n} B`;
	const i = Math.min(Math.floor(Math.log10(n * 1.0005) / 3), 4);
	const v = n / 1000 ** i;
	return `${v < 10 ? v.toFixed(1) : Math.round(v)} ${['B', 'kB', 'MB', 'GB', 'TB'][i]}`;
}

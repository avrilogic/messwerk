/** Lets the browser save a file. */
export function download(name: string, content: Blob) {
	const url = URL.createObjectURL(content);
	const a = document.createElement('a');
	a.href = url;
	a.download = name;
	a.click();
	setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

/** A table as CSV: commas, points in numbers, quotes where a cell needs them. */
export function csv(head: string[], rows: Iterable<(string | number)[]>): Blob {
	const cell = (c: string | number) => (typeof c === 'string' && /[",\n]/.test(c) ? `"${c.replaceAll('"', '""')}"` : String(c));
	const parts = [head.map(cell).join(',') + '\n'];
	for (const r of rows) parts.push(r.map(cell).join(',') + '\n');
	return new Blob(parts, { type: 'text/csv;charset=utf-8' });
}

/** A name for a file, with the time and without characters that disturb. */
export function fileName(what: string, end: string, at = new Date()): string {
	const two = (n: number) => String(n).padStart(2, '0');
	const day = `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;
	const time = `${two(at.getHours())}${two(at.getMinutes())}${two(at.getSeconds())}`;
	return `${what.replace(/[^\p{L}\p{N}._-]+/gu, '-')}-${day}-${time}.${end}`;
}

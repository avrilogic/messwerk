// The geometry of the line chart. Pure.
export interface ChartPoint {
	t: number;
	v: number | null;
}

/** Lowest and highest of the curve with some air around it. */
export function domain(points: ChartPoint[]): [low: number, high: number] {
	let [low, high] = [Infinity, -Infinity];
	for (const { v } of points) {
		if (v === null) continue;
		low = Math.min(low, v);
		high = Math.max(high, v);
	}
	if (low > high) return [0, 1];
	// A still value must not look like wild noise: at least 1 % of its size.
	const span = Math.max(high - low, Math.max(Math.abs(low), Math.abs(high)) * 0.01, 1e-12);
	const middle = (low + high) / 2;
	return [middle - span * 0.6, middle + span * 0.6];
}

/**
 * The curve as an SVG path. It breaks where nothing was measured, also where
 * two points are further apart than `gap`. With more points than `most`, each
 * group of them leaves its lowest and its highest.
 */
export function path(points: ChartPoint[], x: (t: number) => number, y: (v: number) => number, gap: number, most = 1500): string {
	const size = Math.max(1, Math.ceil((2 * points.length) / most));
	const keep: ChartPoint[] = [];
	if (size <= 2) keep.push(...points);
	else {
		for (let i = 0; i < points.length; i += size) {
			const group = points.slice(i, i + size);
			const hole = group.find((p) => p.v === null);
			const seen = group.filter((p): p is { t: number; v: number } => p.v !== null);
			if (seen.length) {
				const low = seen.reduce((a, b) => (b.v < a.v ? b : a));
				const high = seen.reduce((a, b) => (b.v > a.v ? b : a));
				keep.push(...(low.t < high.t ? [low, high] : low === high ? [low] : [high, low]));
			}
			if (hole) keep.push(hole);
		}
	}
	let d = '';
	let last: number | undefined;
	for (const { t, v } of keep) {
		if (v === null) {
			last = undefined;
			continue;
		}
		const broken = last === undefined || t - last > gap * size;
		d += `${broken ? 'M' : 'L'}${x(t).toFixed(1)} ${y(v).toFixed(1)}`;
		last = t;
	}
	return d;
}

/** The index of the point nearest to a time. The points are in order. */
export function nearest(points: ChartPoint[], t: number): number {
	let [a, b] = [0, points.length - 1];
	while (b - a > 1) {
		const middle = (a + b) >> 1;
		if (points[middle]!.t < t) a = middle;
		else b = middle;
	}
	return b < 0 ? -1 : Math.abs(points[a]!.t - t) <= Math.abs(points[b]!.t - t) ? a : b;
}

const steps = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400].map((s) => s * 1000);

/** Round times between from and to, at most `most`; counted from `zero`. */
export function timeTicks(from: number, to: number, most: number, zero = 0): number[] {
	const step = steps.find((s) => (to - from) / s <= most) ?? Math.ceil((to - from) / most / 86_400_000) * 86_400_000;
	const list: number[] = [];
	for (let t = zero + Math.ceil((from - zero) / step) * step; t <= to; t += step) list.push(t);
	return list;
}

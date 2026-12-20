<script lang="ts">
	// One curve over time, with a crosshair. Show the numbers elsewhere too.
	import { domain, nearest, path, timeTicks, type ChartPoint } from '#lib/chart.js';
	import { duration, prefixOf, si, ticks } from '#lib/units.js';

	let {
		points,
		unit,
		from,
		to,
		label,
		elapsed = false,
		fill = false,
		gap = 5_000
	}: {
		points: ChartPoint[];
		unit: string;
		/** What the axis covers, in milliseconds since 1970. */
		from: number;
		to: number;
		label: string;
		/** Counts the time from `from` on instead of showing the clock. */
		elapsed?: boolean;
		/** As high as what surrounds it, and not a height of its own. */
		fill?: boolean;
		/** Milliseconds without a point that interrupt the line. */
		gap?: number;
	} = $props();

	const pad = { top: 12, right: 12, bottom: 26, left: 68 };
	let width = $state(0);
	let height = $state(0);

	const shown = $derived(points.filter((p) => p.t >= from && p.t <= to));
	const range = $derived(domain(shown));
	const x = $derived((t: number) => pad.left + ((t - from) / Math.max(to - from, 1)) * (width - pad.left - pad.right));
	const y = $derived((v: number) => height - pad.bottom - ((v - range[0]) / (range[1] - range[0])) * (height - pad.top - pad.bottom));

	// One prefix for the whole axis, and as many digits as the steps need.
	const measured = $derived(shown.some((p) => p.v !== null));
	const values = $derived(measured ? ticks(range[0], range[1], Math.max(2, Math.min(6, Math.floor(height / 45)))) : []);
	const scale = $derived(prefixOf(Math.max(Math.abs(range[0]), Math.abs(range[1])), unit));
	const digits = $derived(values.length > 1 ? Math.max(0, -Math.floor(Math.log10((values[1]! - values[0]!) / scale[0]) + 1e-9)) : 0);
	const times = $derived(timeTicks(from, to, Math.max(2, Math.floor(width / 110)), elapsed ? from : new Date(from).setHours(0, 0, 0, 0)));

	const clock = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' });
	const dayClock = new Intl.DateTimeFormat(undefined, { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
	const time = (t: number) => (elapsed ? duration((t - from) / 1000) : (to - from > 43_200_000 ? dayClock : clock).format(t));

	let picked = $state<number>();
	const point = $derived(picked === undefined ? undefined : shown[Math.min(picked, shown.length - 1)]);

	function move(e: PointerEvent) {
		const r = (e.currentTarget as Element).getBoundingClientRect();
		const t = from + ((e.clientX - r.left - pad.left) / (width - pad.left - pad.right)) * (to - from);
		const i = nearest(shown, t);
		picked = i < 0 ? undefined : i;
	}
	function key(e: KeyboardEvent) {
		const by = { ArrowLeft: -1, ArrowRight: 1, PageUp: 20, PageDown: -20 }[e.key];
		if (e.key === 'Escape') picked = undefined;
		if (!by || !shown.length) return;
		e.preventDefault();
		picked = Math.max(0, Math.min(shown.length - 1, (picked ?? shown.length - 1) + by));
	}
</script>

<!-- The drawing lies on top of the box, so that the box can become narrower again. -->
<div class="relative overflow-hidden {fill ? 'h-full' : 'h-70'}" bind:clientWidth={width} bind:clientHeight={height}>
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<svg
		{width}
		{height}
		role="img"
		aria-label={label}
		tabindex="0"
		class="absolute outline-none focus-visible:ring-2 focus-visible:ring-inset"
		onpointermove={move}
		onpointerleave={() => (picked = undefined)}
		onblur={() => (picked = undefined)}
		onkeydown={key}
	>
		{#each values as v (v)}
			<line x1={pad.left} x2={width - pad.right} y1={y(v)} y2={y(v)} class="stroke-[#24292c]" />
			<text x={pad.left - 8} y={y(v)} dy="0.32em" text-anchor="end" class="fill-muted-foreground text-xs tabular-nums">
				{(v / scale[0]).toFixed(digits)} {scale[1]}{unit}
			</text>
		{/each}
		{#each times as t (t)}
			<text x={x(t)} y={height - 8} text-anchor="middle" class="fill-muted-foreground text-xs tabular-nums">{time(t)}</text>
		{/each}
		<path d={path(shown, x, y, gap)} fill="none" class="stroke-foreground" stroke-width="1.75" stroke-linejoin="round" />
		{#if point}
			<line x1={x(point.t)} x2={x(point.t)} y1={pad.top} y2={height - pad.bottom} class="stroke-muted-foreground" />
			{#if point.v !== null}
				<circle cx={x(point.t)} cy={y(point.v)} r="4.5" class="fill-foreground stroke-screen" stroke-width="2" />
			{/if}
		{/if}
	</svg>
	{#if point}
		<div
			class="pointer-events-none absolute top-3 rounded-sm border border-key-light bg-strip/90 px-2 py-1.5"
			style={x(point.t) > width / 2 ? `right: ${width - x(point.t) + 10}px` : `left: ${x(point.t) + 10}px`}
			role="status"
		>
			<div class="font-semibold">{point.v === null ? 'OL' : si(point.v, unit, 4)}</div>
			<div class="text-muted-foreground">{time(point.t)}</div>
		</div>
	{/if}
	{#if !measured}
		<p class="absolute inset-0 grid place-content-center text-sm text-muted-foreground">
			{shown.length ? 'Out of range the whole time (OL)' : 'Nothing measured yet'}
		</p>
	{/if}
</div>

<script lang="ts">
	// The numbers behind a curve, newest first.
	import { si } from '#lib/units.js';
	import type { Point } from './meter.js';

	let { points, unit, most = 200 }: { points: Point[]; unit: string; most?: number } = $props();
	const rows = $derived(points.slice(-most).reverse());
	const time = new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'medium' });
</script>

<table class="w-full text-[0.9375rem]">
	<thead class="sticky top-0 bg-strip text-left text-muted-foreground">
		<tr><th class="px-3 py-1.5 font-normal">Time</th><th class="px-3 py-1.5 text-right font-normal">Value</th></tr>
	</thead>
	<tbody>
		{#each rows as p (p.t)}
			<tr class="border-t border-card">
				<td class="px-3 py-1">{time.format(p.t)}</td>
				<td class="px-3 py-1 text-right font-semibold">{p.v === null ? 'OL' : si(p.v, unit, 4)}</td>
			</tr>
		{/each}
	</tbody>
</table>
{#if points.length > most}
	<p class="px-3 py-2 text-muted-foreground">The last {most} of {points.length} points; the CSV file has all of them.</p>
{/if}

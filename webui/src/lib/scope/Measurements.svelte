<script lang="ts">
	// What was measured, a line for every channel. A phone shows the four that
	// are asked for most.
	import type { ScopeFrame, ScopeSettings } from '#lib/gen/messwerk/v1/scope_pb.js';
	import { si, toStep } from '#lib/units.js';
	import { traceColors } from './screen.js';

	let { frame, settings }: { frame: ScopeFrame | undefined; settings: ScopeSettings } = $props();
	const traces = $derived(frame?.traces.filter((t) => settings.channels[t.channel - 1]!.on) ?? []);

	// The widths are for a phone, where the mean with its name needs the most.
	const columns = [
		{ name: 'Frequency', unit: '', more: false, width: 'w-[22%] lg:w-auto' },
		{ name: 'Peak to peak', unit: 'Vpp', more: false, width: 'w-[23%] lg:w-auto' },
		{ name: 'Minimum', unit: 'min', more: true },
		{ name: 'Maximum', unit: 'max', more: true },
		{ name: 'Mean', unit: 'mean', more: false, width: 'w-[28%] lg:w-auto' },
		{ name: 'RMS', unit: 'rms', more: true },
		{ name: 'Duty cycle', unit: 'duty', more: false }
	];
	function values(t: ScopeFrame['traces'][number]) {
		const m = t.measurements!;
		const c = settings.channels[t.channel - 1]!;
		// A hundredth of a field is finer than the converter.
		const v = (x: number) => si(toStep(x, (c.voltsPerDiv * c.probe) / 100), 'V');
		return [
			m.frequency ? si(m.frequency, 'Hz', 4) : '–',
			`${v(m.max - m.min)}pp`,
			v(m.min),
			v(m.max),
			v(m.mean),
			v(m.rms),
			m.frequency ? `${(m.duty * 100).toFixed(1)} %` : '–'
		];
	}
</script>

<table class="my-1.5 w-full table-fixed text-[0.9375rem]/6">
	<caption class="sr-only">Measurements</caption>
	<colgroup>
		<col class="w-9" />
		{#each columns as c (c.name)}<col class="{c.width ?? ''} {c.more ? 'hidden lg:table-column' : ''}" />{/each}
	</colgroup>
	<thead class="sr-only">
		<tr><th>Channel</th>{#each columns as c (c.name)}<th class={c.more ? 'hidden lg:table-cell' : ''}>{c.name}</th>{/each}</tr>
	</thead>
	<tbody>
		{#each [1, 2] as ch (ch)}
			{@const t = traces.find((t) => t.channel === ch)}
			<tr class="h-6">
				<th scope="row" class="text-center font-semibold" style="color: {traceColors[ch - 1]}">{ch}</th>
				{#if t}
					{@const list = values(t)}
					{#each columns as c, i (c.name)}
						<td class="truncate pr-1 {c.more ? 'hidden lg:table-cell' : ''}">
							{#if i > 1}<span class="text-muted-foreground {i === 4 ? '' : 'hidden lg:inline'}" aria-hidden="true">{i === 4 ? 'avg' : c.unit}&nbsp;</span
								>{/if}{list[i]}
						</td>
					{/each}
				{:else}
					<td colspan="4" class="text-muted-foreground">{settings.channels[ch - 1]!.on ? '–' : 'off'}</td>
				{/if}
			</tr>
		{/each}
	</tbody>
</table>

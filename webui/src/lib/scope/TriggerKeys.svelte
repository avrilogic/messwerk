<script lang="ts">
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Turn from '#lib/bench/Turn.svelte';
	import { ofNumber } from '#lib/bench/turning.js';
	import { ScopeSlope, ScopeTriggerMode, type ScopeTrigger } from '#lib/gen/messwerk/v1/scope_pb.js';
	import { si } from '#lib/units.js';
	import type { ScopeView } from './scope.svelte.js';
	import { rolls, rows, voltsPerDiv } from './screen.js';

	let { view }: { view: ScopeView } = $props();
	const s = $derived(view.settings!);
	const t = $derived(s.trigger!);
	const off = $derived(rolls(s));
	const measured = $derived(view.frame?.traces.find((x) => x.channel === t.source)?.measurements);
	const change = (how: (t: ScopeTrigger) => void) => view.change((s) => how(s.trigger!));

	const turning = $derived.by(() => {
		const perField = voltsPerDiv(s, t.source);
		const middle = -s.channels[t.source - 1]!.position * perField;
		const range = { value: t.level, min: middle - (perField * rows) / 2, max: middle + (perField * rows) / 2, step: perField / 10 };
		return ofNumber(`trigger level, channel ${t.source}`, range, (v) => si(v, 'V'), (v) => change((t) => (t.level = v)));
	});
</script>

<Turn {turning} disabled={off} />
<Keys title="Trigger">
	<Key name="Channel" value="CH{t.source}" disabled={off} onclick={() => change((t) => (t.source = 3 - t.source))} />
	<Key
		name="Edge"
		value={t.slope === ScopeSlope.FALLING ? 'Falling' : 'Rising'}
		disabled={off}
		onclick={() => change((t) => (t.slope = t.slope === ScopeSlope.FALLING ? ScopeSlope.RISING : ScopeSlope.FALLING))}
	/>
	<Key
		name="Without one"
		value={t.mode === ScopeTriggerMode.NORMAL ? 'Wait' : 'Show'}
		label={t.mode === ScopeTriggerMode.NORMAL
			? 'Without a trigger: wait and keep the last picture (normal)'
			: 'Without a trigger: show the signal anyway (automatic)'}
		disabled={off}
		onclick={() => change((t) => (t.mode = t.mode === ScopeTriggerMode.NORMAL ? ScopeTriggerMode.AUTO : ScopeTriggerMode.NORMAL))}
	/>
	<Key
		name="Level to"
		value="Middle"
		label="Put the level in the middle of the signal"
		disabled={off || !measured}
		onclick={() => change((t) => (t.level = Number(((measured!.min + measured!.max) / 2).toPrecision(3))))}
	/>
</Keys>
{#if off}<p class="px-0.5 text-muted-foreground">From 50 ms per field on the picture rolls and needs no trigger.</p>{/if}

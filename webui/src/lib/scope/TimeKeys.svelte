<script lang="ts">
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Turn from '#lib/bench/Turn.svelte';
	import { ofList, ofNumber } from '#lib/bench/turning.js';
	import { round } from '#lib/units.js';
	import type { ScopeView } from './scope.svelte.js';
	import { rolls } from './screen.js';

	let { view }: { view: ScopeView } = $props();
	const s = $derived(view.settings!);
	const rolling = $derived(rolls(s));
	let turns = $state<'time' | 'trigger'>('time');
	const percent = (v: number) => `${Math.round(v)} %`;
	const place = (v: number) => view.change((s) => (s.trigger!.position = v));

	const turning = $derived(
		turns === 'time' || rolling
			? ofList('per field', view.timesPerDiv, Number(s.timePerDivNs), (v) => round(v / 1e9, 's'), (v) =>
					view.change((s) => (s.timePerDivNs = BigInt(v)))
				)
			: ofNumber('trigger, from the left', { value: s.trigger!.position * 100, min: 0, max: 100, step: 5 }, percent, (v) => place(v / 100))
	);
</script>

<Turn {turning} />
<Keys title="Time">
	<Key name="Per field" value={round(Number(s.timePerDivNs) / 1e9, 's')} pressed={turns === 'time' || rolling} onclick={() => (turns = 'time')} />
	<Key
		name="Trigger at"
		value={percent(s.trigger!.position * 100)}
		pressed={turns === 'trigger' && !rolling}
		disabled={rolling}
		onclick={() => (turns = 'trigger')}
	/>
	<Key name="Show more" value="Before" disabled={rolling} onclick={() => place(0.9)} label="Trigger at the right: show what came before it" />
	<Key name="Show more" value="After" disabled={rolling} onclick={() => place(0.1)} label="Trigger at the left: show what comes after it" />
</Keys>
{#if rolling}<p class="px-0.5 text-muted-foreground">From 50 ms per field on the picture rolls and needs no trigger.</p>{/if}

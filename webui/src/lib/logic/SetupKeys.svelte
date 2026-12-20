<script lang="ts">
	// What the next capture will be.
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Pick from '#lib/bench/Pick.svelte';
	import Turn from '#lib/bench/Turn.svelte';
	import { ofList } from '#lib/bench/turning.js';
	import { LogicEdge, type LogicTrigger } from '#lib/gen/messwerk/v1/logic_pb.js';
	import { round } from '#lib/units.js';
	import { channelCount, channelsOf } from './logic.js';
	import type { LogicView } from './logic.svelte.js';

	let { view, which }: { view: LogicView; which: 'channels' | 'time' | 'trigger' } = $props();
	const s = $derived(view.settings!);
	const t = $derived(s.trigger!);
	const all = Array.from({ length: channelCount }, (_, i) => i);
	const activity = (ch: number) => view.capture?.activity.find((a) => a.channel === ch);
	const trigger = (how: (t: LogicTrigger) => void) => view.change((s) => how(s.trigger!));

	function toggle(ch: number) {
		view.change((s) => {
			const channels = s.channels ^ (1 << ch);
			if (!channels) return;
			s.channels = channels;
			// A trigger needs a channel that is taken.
			if (!((channels >> s.trigger!.channel) & 1)) s.trigger!.channel = channelsOf(channels)[0]!;
		});
	}

	let turns = $state<'rate' | 'length'>('rate');
	const rates = $derived(view.rates.filter((r) => s.channels <= 0xff || r <= 12e6).toSorted((a, b) => a - b));
	const lengths = $derived(
		[1, 10, 100, 1e3, 1e4].flatMap((p) => [1, 2, 5].map((m) => m * p * 1000)).filter((us) => (us / 1e6) * s.rate <= view.mostSamples)
	);
	const turning = $derived(
		turns === 'rate'
			? ofList('samples per second', rates, s.rate, (r) => round(r, 'S/s'), (r) => view.change((s) => (s.rate = r)))
			: ofList(
					'length',
					// It may stand between the round ones.
					[...new Set([...lengths, Number(s.lengthUs)])].toSorted((a, b) => a - b),
					Number(s.lengthUs),
					(us) => round(us / 1e6, 's'),
					(us) => view.change((s) => (s.lengthUs = BigInt(us)))
				)
	);
	const edges = {
		[LogicEdge.UNSPECIFIED]: 'None',
		[LogicEdge.RISING]: 'Rising',
		[LogicEdge.FALLING]: 'Falling',
		[LogicEdge.EITHER]: 'Either'
	};
	const off = $derived(t.edge === LogicEdge.UNSPECIFIED);
</script>

{#if which === 'channels'}
	<Keys title="Channels" across={8} beside={4}>
		{#each all as ch (ch)}
			{@const a = activity(ch)}
			<Key
				value={String(ch)}
				label="Channel {ch}{a ? (a.edges ? `, ${a.edges} edges` : `, always ${a.high ? 'high' : 'low'}`) : ''}"
				pressed={((s.channels >> ch) & 1) === 1}
				onclick={() => toggle(ch)}
			/>
		{/each}
	</Keys>
	<Keys across={3}>
		<Key value="0 to 7" onclick={() => view.change((s) => (s.channels = 0xff))} />
		<Key value="All 16" onclick={() => view.change((s) => (s.channels = 0xffff))} />
		<Key
			value="Busy ones"
			label="Only those that changed in the last capture"
			disabled={!view.capture?.activity.some((a) => a.edges)}
			onclick={() =>
				view.change((s) => {
					s.channels = view.capture!.activity.reduce((m, a) => (a.edges ? m | (1 << a.channel) : m), 0);
					if (!((s.channels >> s.trigger!.channel) & 1)) s.trigger!.channel = channelsOf(s.channels)[0]!;
				})}
		/>
	</Keys>
	<p class="px-0.5 text-muted-foreground">Up to 5 V. Connect the ground too. With channels 8 to 15 the limit is 12 MS/s.</p>
{:else if which === 'time'}
	<Turn {turning} />
	<Keys title="Speed and length" across={2}>
		<Key name="Speed" value={round(s.rate, 'S/s')} pressed={turns === 'rate'} onclick={() => (turns = 'rate')} />
		<Key name="Length" value={round(Number(s.lengthUs) / 1e6, 's')} pressed={turns === 'length'} onclick={() => (turns = 'length')} />
	</Keys>
	<p class="px-0.5 text-muted-foreground">
		Four samples or more for the shortest pulse are enough. The slower, the longer it can be.
	</p>
{:else}
	<Keys title="Trigger">
		{#each [LogicEdge.UNSPECIFIED, LogicEdge.RISING, LogicEdge.FALLING, LogicEdge.EITHER] as const as e (e)}
			<Key value={edges[e]} pressed={t.edge === e} onclick={() => trigger((t) => (t.edge = e))} />
		{/each}
	</Keys>
	<Keys across={2}>
		<Pick
			name="On channel"
			disabled={off}
			options={channelsOf(s.channels).map((ch) => ({ value: ch, label: String(ch) }))}
			value={t.channel}
			onchange={(ch) => trigger((t) => (t.channel = ch))}
		/>
		<Pick
			name="Before it"
			disabled={off}
			options={[0, 0.1, 0.25, 0.5, 0.75, 0.9].map((v) => ({ value: v, label: `${v * 100} %` }))}
			value={s.before}
			onchange={(v) => view.change((s) => (s.before = v))}
		/>
	</Keys>
	<p class="px-0.5 text-muted-foreground">
		{off ? 'The capture starts at once.' : 'The capture waits for the edge and keeps a part of what came before it.'}
	</p>
{/if}

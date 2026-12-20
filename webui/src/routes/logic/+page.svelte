<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { access } from '#lib/access/access.svelte.js';
	import Operate from '#lib/access/Operate.svelte';
	import { errorText } from '#lib/api.js';
	import Box from '#lib/bench/Box.svelte';
	import Instrument from '#lib/bench/Instrument.svelte';
	import Key from '#lib/bench/Key.svelte';
	import { forThePage } from '#lib/bench/keyboard.js';
	import Save from '#lib/bench/Save.svelte';
	import { csv, download, fileName } from '#lib/download.js';
	import { LogicDoing, LogicEdge, type LogicMessage } from '#lib/gen/messwerk/v1/logic_pb.js';
	import DecodeKeys from '#lib/logic/DecodeKeys.svelte';
	import { Decoder } from '#lib/logic/decoder.svelte.js';
	import { channelsOf, line, move, secondsAt, zoom } from '#lib/logic/logic.js';
	import { Decoding, LogicView } from '#lib/logic/logic.svelte.js';
	import LogicScreen from '#lib/logic/LogicScreen.svelte';
	import Messages from '#lib/logic/Messages.svelte';
	import SetupKeys from '#lib/logic/SetupKeys.svelte';
	import { round } from '#lib/units.js';

	const view = new LogicView();
	$effect(() => view.follow());
	const decoder = new Decoder();
	const decoding = new Decoding();
	$effect(() => void decoding.load(view.capture?.number, decoder.request));

	let chosen = $state<'channels' | 'time' | 'trigger' | 'decode'>('decode');
	const s = $derived(view.settings);
	const c = $derived(view.capture);
	const protocol = $derived(decoder.choice.protocol);
	const busy = $derived(view.doing !== LogicDoing.NOTHING);
	const lanes = $derived(c ? decoder.lanes(c.settings!) : []);
	const doing = $derived(
		view.doing === LogicDoing.WAITING
			? 'Waiting for the trigger'
			: view.doing === LogicDoing.TAKING
				? `Recording ${Math.round(view.taken * 100)} %`
				: c
					? 'Captured'
					: view.ready
						? 'Ready'
						: ''
	);

	async function toggle() {
		try {
			await view.toggle();
		} catch (err) {
			toast.error(errorText(err));
		}
	}
	const closer = (by: number) => c && view.show(zoom(view.part, by, 0.5, c.samples));
	function jump(m: LogicMessage) {
		const size = Math.max((m.end - m.start) * 1.4, 40);
		const from = (m.start + m.end - size) / 2;
		view.show({ from, to: from + size });
	}

	const saveVcd = () => {
		const a = document.createElement('a');
		a.href = `/media/logic/${c!.number}.vcd`;
		a.download = fileName('logic', 'vcd');
		a.click();
	};
	const saveMessages = () =>
		download(
			fileName('messages', 'csv'),
			csv(
				['start_s', 'end_s', 'kind', 'content', 'problem'],
				decoding.messages.map((m) => {
					const l = line(m, protocol || 'uart', decoder.bits, decoder.choice.format);
					const at = (n: number) => Number(secondsAt(c!, n).toPrecision(9));
					return [at(m.start), at(m.end), l.who, l.what, l.wrong];
				})
			)
		);

	function keyboard(e: KeyboardEvent) {
		if (!forThePage(e) || !c) return;
		const by = (view.part.to - view.part.from) / 8;
		if (e.key === ' ' && access.mayOperate) void toggle();
		else if (e.key === 'ArrowLeft') view.show(move(view.part, -by, c.samples));
		else if (e.key === 'ArrowRight') view.show(move(view.part, by, c.samples));
		else if (e.key === '+') closer(0.5);
		else if (e.key === '-') closer(2);
		else if (e.key === 'f') view.fit();
		else return;
		e.preventDefault();
	}
	const edge = { [LogicEdge.UNSPECIFIED]: '', [LogicEdge.RISING]: '↑', [LogicEdge.FALLING]: '↓', [LogicEdge.EITHER]: '↕' };
</script>

<svelte:head><title>Logic analyzer · messwerk</title></svelte:head>
<svelte:window onkeydown={keyboard} />

<Instrument
	name="Logic"
	state={doing}
	tone={busy ? 'stop' : c ? 'go' : 'calm'}
	info={c ? `${round(c.settings!.rate, 'S/s')}, ${round(c.samples / c.settings!.rate, 's')}${c.cut ? ', cut off' : ''}` : ''}
	hint="Space captures, arrows move, + and − zoom, F fits"
	problem={view.problem || view.failure}
>
	{#snippet screen()}
		{#if c}
			<LogicScreen
				capture={c}
				part={view.part}
				{lanes}
				messages={decoding.messages}
				{protocol}
				bits={decoder.bits}
				format={decoder.choice.format}
				onpart={(p) => view.show(p)}
			/>
		{:else}
			<div class="absolute inset-0 grid place-content-center gap-2 p-6 text-center text-muted-foreground">
				<p class="text-base font-semibold text-foreground">Nothing captured yet</p>
				<p class="max-w-sm text-balance">
					Choose the channels and the speed, then press Capture. The Hantek 6022BL becomes a logic analyzer when its H/P button is out
					(P) and it is plugged in again.
				</p>
			</div>
		{/if}
	{/snippet}
	{#snippet values()}
		{#if c && protocol}
			{#if decoding.messages.length}
				<Messages
					messages={decoding.messages}
					capture={c}
					{protocol}
					bits={decoder.bits}
					format={decoder.choice.format}
					part={view.part}
					onjump={jump}
				/>
				{#if decoding.more}<p class="px-3 pb-1.5 text-muted-foreground">There are more; these are the first {decoding.messages.length}.</p>{/if}
			{:else if decoding.problem}
				<p class="px-3 py-2 text-muted-foreground" role="status">{decoding.problem}</p>
			{/if}
		{/if}
	{/snippet}
	{#snippet boxes()}
		{#if s}
			{@const t = s.trigger!}
			<Box name="Channels" value="{channelsOf(s.channels).length} of 16" chosen={chosen === 'channels'} onclick={() => (chosen = 'channels')} />
			<Box
				name="Speed"
				value={round(s.rate, 'S/s')}
				more="for {round(Number(s.lengthUs) / 1e6, 's')}"
				chosen={chosen === 'time'}
				onclick={() => (chosen = 'time')}
			/>
			<Box
				name="Trigger"
				value={t.edge === LogicEdge.UNSPECIFIED ? 'None' : `${t.channel} ${edge[t.edge]}`}
				colour="var(--trigger)"
				chosen={chosen === 'trigger'}
				onclick={() => (chosen = 'trigger')}
			/>
			<Box
				name="Decode"
				value={protocol ? { uart: 'UART', i2c: 'I²C', spi: 'SPI' }[protocol] : 'Off'}
				more={decoding.messages.length ? `${decoding.messages.length}${decoding.more ? '+' : ''} messages` : ''}
				colour="var(--info)"
				chosen={chosen === 'decode'}
				onclick={() => (chosen = 'decode')}
			/>
		{/if}
	{/snippet}
	{#snippet panel()}
		{#if chosen === 'decode'}
			<DecodeKeys {decoder} channels={c?.settings!.channels ?? s?.channels ?? 0xff} baud={decoding.baud} />
		{:else if s}
			<Operate><SetupKeys {view} which={chosen} /></Operate>
		{/if}
	{/snippet}
	{#snippet actions()}
		<Operate>
			<Key wide size="flex-[2.4]" value={busy ? 'Stop' : 'Capture'} tone={busy ? 'stop' : 'go'} disabled={!busy && !view.ready} onclick={toggle} />
		</Operate>
		<Key wide value="−" label="Show more time" disabled={!c} onclick={() => closer(2)} />
		<Key wide value="+" label="Show less time" disabled={!c} onclick={() => closer(0.5)} />
		<Key wide value="Fit" label="Show everything" disabled={!c} onclick={() => view.fit()} />
		<Save
			disabled={!c}
			items={[
				{ text: 'Capture (VCD)', save: saveVcd },
				...(decoding.messages.length ? [{ text: 'Messages (CSV)', save: saveMessages }] : [])
			]}
		/>
	{/snippet}
</Instrument>

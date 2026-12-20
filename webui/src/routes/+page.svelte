<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { access } from '#lib/access/access.svelte.js';
	import Operate from '#lib/access/Operate.svelte';
	import { errorText, scopes } from '#lib/api.js';
	import Box from '#lib/bench/Box.svelte';
	import Instrument from '#lib/bench/Instrument.svelte';
	import Key from '#lib/bench/Key.svelte';
	import { forThePage } from '#lib/bench/keyboard.js';
	import Save from '#lib/bench/Save.svelte';
	import { csv, download, fileName } from '#lib/download.js';
	import { ScopeRun, ScopeSlope, ScopeTriggerMode } from '#lib/gen/messwerk/v1/scope_pb.js';
	import ChannelKeys from '#lib/scope/ChannelKeys.svelte';
	import Measurements from '#lib/scope/Measurements.svelte';
	import ScopeScreen from '#lib/scope/ScopeScreen.svelte';
	import TimeKeys from '#lib/scope/TimeKeys.svelte';
	import TriggerKeys from '#lib/scope/TriggerKeys.svelte';
	import { ScopeView } from '#lib/scope/scope.svelte.js';
	import { rolls, status, traceColors, triggerColor, voltsPerDiv } from '#lib/scope/screen.js';
	import { round, si } from '#lib/units.js';

	const view = new ScopeView();
	$effect(() => view.follow());

	let canvas = $state<HTMLCanvasElement>();
	let searching = $state(false);
	let chosen = $state<'1' | '2' | 'time' | 'trigger'>('time');
	const s = $derived(view.settings);
	const doing = $derived(searching ? 'Looking for a signal' : status(view));

	async function act(call: () => Promise<unknown>) {
		try {
			await call();
		} catch (err) {
			toast.error(errorText(err));
		}
	}
	const run = (run: ScopeRun) => act(() => scopes.runScope({ run }));
	const toggle = () => run(view.running ? ScopeRun.STOP : ScopeRun.RUN);
	async function auto() {
		searching = true;
		await act(() => scopes.autoSetScope({}));
		searching = false;
	}
	const saveCsv = () =>
		act(async () => {
			const { frame } = await scopes.getScopeCapture({});
			const traces = frame!.traces;
			const rows = function* () {
				for (let i = 0; i < traces[0]!.low.length; i++) {
					yield [
						Number((frame!.start + i * frame!.step).toPrecision(9)),
						...traces.map((t) => Number((t.low[i]! * t.scale + t.offset).toPrecision(6)))
					];
				}
			};
			download(fileName('oscilloscope', 'csv'), csv(['time_s', ...traces.map((t) => `ch${t.channel}_V`)], rows()));
		});
	const savePicture = () => canvas?.toBlob((b) => b && download(fileName('oscilloscope', 'png'), b));

	function keyboard(e: KeyboardEvent) {
		if (!access.mayOperate || !forThePage(e)) return;
		if (e.key === ' ') void toggle();
		else if (e.key === 's') void run(ScopeRun.SINGLE);
		else if (e.key === 'a') void auto();
		else return;
		e.preventDefault();
	}
</script>

<svelte:head><title>Oscilloscope · messwerk</title></svelte:head>
<svelte:window onkeydown={keyboard} />

<Instrument
	name="Scope"
	state={doing}
	tone={!view.ready ? 'calm' : !view.running ? 'stop' : view.frame?.triggered && !view.waiting ? 'go' : 'calm'}
	info={view.frame ? si(view.frame.sampleRate, 'S/s') : ''}
	hint="Space runs and stops, S takes a single picture, A sets everything"
	problem={view.problem}
>
	{#snippet screen()}
		{#if s}
			<ScopeScreen
				settings={s}
				frame={view.frame}
				status={doing}
				operable={access.mayOperate}
				onchange={(how) => view.change(how)}
				bind:canvas
			/>
		{/if}
	{/snippet}
	{#snippet values()}
		{#if s}<Measurements frame={view.frame} settings={s} />{/if}
	{/snippet}
	{#snippet boxes()}
		{#if s}
			{#each s.channels as c, i (i)}
				{@const id = i ? '2' : '1'}
				<Box
					name="CH{id} {c.ac ? 'AC' : 'DC'}"
					value={c.on ? round(voltsPerDiv(s, i + 1), 'V') : 'Off'}
					more={c.on ? `${c.probe}×${c.invert ? ', inverted' : ''}` : ''}
					colour={traceColors[i]}
					chosen={chosen === id}
					onclick={() => (chosen = id)}
				/>
			{/each}
			<Box
				name="Time"
				value={round(Number(s.timePerDivNs) / 1e9, 's')}
				more="per field"
				chosen={chosen === 'time'}
				onclick={() => (chosen = 'time')}
			/>
			<Box
				name="Trigger {s.trigger!.source}{s.trigger!.slope === ScopeSlope.FALLING ? '↓' : '↑'}"
				value={rolls(s) ? 'Rolls' : si(s.trigger!.level, 'V')}
				more={rolls(s) ? '' : s.trigger!.mode === ScopeTriggerMode.NORMAL ? 'waits' : 'shows anyway'}
				colour={triggerColor}
				chosen={chosen === 'trigger'}
				onclick={() => (chosen = 'trigger')}
			/>
		{/if}
	{/snippet}
	{#snippet panel()}
		{#if s}
			<Operate>
				{#if chosen === 'time'}<TimeKeys {view} />
				{:else if chosen === 'trigger'}<TriggerKeys {view} />
				{:else}{#key chosen}<ChannelKeys {view} channel={Number(chosen)} />{/key}{/if}
			</Operate>
		{/if}
	{/snippet}
	{#snippet actions()}
		<Operate>
			<Key wide size="flex-2" value={view.running ? 'Stop' : 'Run'} tone={view.running ? 'stop' : 'go'} onclick={toggle} />
			<Key wide value="Single" onclick={() => run(ScopeRun.SINGLE)} />
			<Key wide value="Auto" disabled={!view.ready} busy={searching} onclick={auto} />
		</Operate>
		<Save
			disabled={!view.frame}
			items={[
				{ text: 'Picture (PNG)', save: savePicture },
				{ text: 'Every sample (CSV)', save: saveCsv }
			]}
		/>
	{/snippet}
</Instrument>

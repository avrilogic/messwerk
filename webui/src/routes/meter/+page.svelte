<script lang="ts">
	import { timestampDate } from '@bufbuild/protobuf/wkt';
	import { toast } from 'svelte-sonner';
	import { goto } from '$app/navigation';
	import { access } from '#lib/access/access.svelte.js';
	import Operate from '#lib/access/Operate.svelte';
	import { errorText, meters } from '#lib/api.js';
	import { bench } from '#lib/bench/bench.svelte.js';
	import Box from '#lib/bench/Box.svelte';
	import Instrument from '#lib/bench/Instrument.svelte';
	import Key from '#lib/bench/Key.svelte';
	import { forThePage } from '#lib/bench/keyboard.js';
	import Keys from '#lib/bench/Keys.svelte';
	import Save from '#lib/bench/Save.svelte';
	import LineChart from '#lib/components/LineChart.svelte';
	import { csv, download, fileName } from '#lib/download.js';
	import { MeterFunction } from '#lib/gen/messwerk/v1/meter_pb.js';
	import { gapOf, interval, look, share, spans, spanText } from '#lib/meter/meter.js';
	import { MeterView } from '#lib/meter/meter.svelte.js';
	import PointsTable from '#lib/meter/PointsTable.svelte';
	import NameDialog from '#lib/recordings/NameDialog.svelte';
	import { duration, si } from '#lib/units.js';

	const view = new MeterView();
	$effect(() => view.follow());

	// What was asked for, until the meter has done it.
	let wanted = $state<{ function: MeterFunction; range: string }>();
	// A value that was frozen here, with the curve as it was.
	let held = $state.raw<{ reading: MeterView['reading']; points: MeterView['points'] }>();
	const now = $derived(held ?? view);
	// The old volts do not stand under "Temperature" meanwhile.
	const reading = $derived(wanted && wanted.function !== now.reading?.function ? undefined : now.reading);
	let busy = $state(false);
	const mode = $derived(wanted?.function ?? reading?.function ?? MeterFunction.UNSPECIFIED);
	const ranges = $derived(view.modes.find((m) => m.function === mode)?.ranges ?? []);
	const range = $derived(wanted ? wanted.range : reading?.autoRange ? '' : (reading?.range ?? ''));
	const idle = $derived(view.ready && !busy);

	async function act(call: () => Promise<unknown>) {
		busy = true;
		held = undefined;
		try {
			await call();
		} catch (err) {
			toast.error(errorText(err));
		} finally {
			busy = false;
			wanted = undefined;
		}
	}
	const select = (f: MeterFunction, r: string) => {
		wanted = { function: f, range: r };
		return act(() => meters.selectMeterMode({ function: f, range: r }));
	};

	let chosen = $state<'measure' | 'range' | 'interval' | 'curve'>('measure');
	// How much of the curve is shown: what was chosen, if the interval still offers it.
	let length = $state(0);
	const offered = $derived(spans(view.interval));
	const span = $derived(offered.includes(length) ? length : (offered[1] ?? offered[0]!));
	let table = $state(false);
	const points = $derived(reading ? now.points : []);
	const end = $derived(now.points.at(-1)?.t ?? Date.now());
	const unit = $derived(look(mode).unit);
	const e = $derived(reading ? view.extremes : undefined);
	const full = $derived(reading && !reading.overload ? share(reading.value, reading.range) : undefined);

	const rec = $derived(view.recording);
	const since = $derived(rec ? duration((bench.now - timestampDate(rec.startedAt!).getTime()) / 1000) : '');
	let naming = $state(false);
	async function stop() {
		const { id, name } = rec!;
		try {
			await meters.stopRecording({ id });
			toast.success(`“${name}” is finished`, { action: { label: 'Show', onClick: () => void goto(`/recordings/${id}`) } });
		} catch (err) {
			toast.error(errorText(err));
		}
	}
	const save = () =>
		download(
			fileName('multimeter', 'csv'),
			csv(['time', `value_${unit}`], points.map((p) => [new Date(p.t).toISOString(), p.v ?? 'OL']))
		);
	const hold = () => (held = held ? undefined : { reading: view.reading, points: view.points });
	function keyboard(e: KeyboardEvent) {
		if (e.key !== ' ' || !view.reading || !forThePage(e)) return;
		hold();
		e.preventDefault();
	}
</script>

<svelte:head><title>{reading ? `${reading.text} ${reading.unit}` : 'Multimeter'} · messwerk</title></svelte:head>
<svelte:window onkeydown={keyboard} />

<Instrument
	name="Meter"
	state={held ? 'Held' : busy ? 'Switching…' : rec ? 'Recording' : view.ready ? 'Live' : ''}
	tone={rec ? 'stop' : held ? 'calm' : 'go'}
	info={rec ? `${rec.name}, ${since}` : ''}
	hint="Space holds the value"
	problem={view.problem}
>
	{#snippet screen()}
		<div class="absolute inset-0 flex flex-col">
			<div class="flex shrink-0 justify-between gap-3 px-3 pt-2.5">
				<span class="font-semibold">{look(mode).label}</span>
				{#if reading}
					<span class="text-right text-muted-foreground">
						{[reading.relative && 'relative', reading.autoRange ? 'auto' : 'fixed', reading.range].filter(Boolean).join(', ')}
					</span>
				{/if}
			</div>
			<div
				class="flex shrink-0 items-baseline justify-end gap-3 px-3 py-3 lg:justify-center lg:py-8 flat:py-1 {busy ? 'opacity-40' : ''}"
				aria-live="off"
			>
				<span class="text-[min(5.5rem,22vw)]/none font-medium lg:text-[9rem]/none flat:text-6xl/none">{reading?.text ?? '– – –'}</span>
				<span class="text-4xl/none text-muted-foreground lg:text-6xl/none flat:text-3xl/none">{reading?.unit ?? ''}</span>
			</div>
			<!-- The bar of an instrument with a pointer: how much of the range it is. -->
			<div class="mx-3 h-2.5 shrink-0 border-b border-key-light flat:hidden" aria-hidden="true">
				{#if full !== undefined}<div class="h-full bg-foreground" style="width: {full * 100}%"></div>{/if}
			</div>
			<dl class="flex shrink-0 items-baseline justify-between px-3 py-2 text-[0.9375rem] flat:py-1">
				{#each [['min', e?.count ? e.min : NaN], ['mean', e?.count ? e.sum / e.count : NaN], ['max', e?.count ? e.max : NaN]] as const as [name, v] (name)}
					<div class="flex gap-1.5">
						<dt class="text-muted-foreground">{name}</dt>
						<dd class="font-semibold">{si(v, unit, 4)}</dd>
					</div>
				{/each}
			</dl>
			<div class="min-h-0 flex-1 {table ? 'overflow-y-auto' : ''}">
				{#if table}
					<PointsTable {points} {unit} />
				{:else}
					<LineChart fill {points} {unit} from={end - span} to={end} gap={gapOf(view.interval)} label="{look(mode).label} over time" />
				{/if}
			</div>
		</div>
	{/snippet}
	{#snippet boxes()}
		<Box
			name="Measure"
			value={[look(mode).short, look(mode).kind].filter(Boolean).join(' ')}
			chosen={chosen === 'measure'}
			onclick={() => (chosen = 'measure')}
		/>
		<Box name="Range" value={range || 'Auto'} chosen={chosen === 'range'} onclick={() => (chosen = 'range')} />
		<Box name="Interval" value={interval(view.interval)} chosen={chosen === 'interval'} onclick={() => (chosen = 'interval')} />
		<Box name="Curve" value={spanText(span)} chosen={chosen === 'curve'} onclick={() => (chosen = 'curve')} />
	{/snippet}
	{#snippet panel()}
		{#if chosen === 'measure'}
			<Operate>
				<Keys title="Measure" beside={2}>
					{#each view.modes as m (m.function)}
						{@const l = look(m.function)}
						<Key
							name={l.kind}
							value={l.short}
							label={l.label}
							pressed={m.function === mode}
							disabled={!idle}
							onclick={() => select(m.function, '')}
						/>
					{/each}
					<Key
						name="Zero"
						value={reading?.relative ? 'On' : 'Off'}
						label="Relative to the present value: {reading?.relative ? 'on' : 'off'}"
						pressed={!!reading?.relative}
						disabled={!idle || !reading}
						onclick={() => act(() => meters.setMeterRelative({ relative: !view.reading?.relative }))}
					/>
				</Keys>
			</Operate>
			{#if look(mode).hint}<p class="px-0.5 text-warning">{look(mode).hint}</p>{/if}
		{:else if chosen === 'range'}
			{#if ranges.length}
				<Operate>
					<Keys title="Range" beside={2}>
						<Key value="Auto" pressed={range === ''} disabled={!idle} onclick={() => select(mode, '')} />
						{#each ranges as r (r)}
							<Key value={r} pressed={range === r} disabled={!idle} onclick={() => select(mode, r)} />
						{/each}
					</Keys>
				</Operate>
			{:else}
				<p class="px-0.5 text-muted-foreground">This measurement has only one range.</p>
			{/if}
		{:else if chosen === 'interval'}
			<Operate>
				<Keys title="Interval" beside={2}>
					{#each view.intervals as s (s)}
						<Key
							value={interval(s)}
							pressed={view.interval === s}
							disabled={!!rec}
							onclick={() => act(() => meters.setMeterInterval({ seconds: s }))}
						/>
					{/each}
				</Keys>
			</Operate>
			<p class="px-0.5 text-muted-foreground">
				{rec
					? 'It stays as it is while a recording runs.'
					: 'How often a reading goes into the curve and into a recording. The display shows every one.'}
			</p>
		{:else}
			<Keys title="Curve" beside={2}>
				{#each offered as s (s)}
					<Key value={spanText(s)} pressed={span === s} onclick={() => (length = s)} />
				{/each}
			</Keys>
			<Keys across={2}>
				<Key name="Show as" value={table ? 'Table' : 'Curve'} onclick={() => (table = !table)} />
				<Key name="Min, mean, max" value="Start again" disabled={!e} onclick={() => view.resetExtremes()} />
			</Keys>
		{/if}
	{/snippet}
	{#snippet actions()}
		<Operate>
			{#if rec}
				<Key wide size="flex-2" value="Stop recording" tone="stop" onclick={stop} />
			{:else}
				<Key wide size="flex-2" value="Record…" disabled={!view.ready || !reading || busy} onclick={() => (naming = true)} />
			{/if}
		</Operate>
		<Key wide value="Hold" pressed={!!held} disabled={!view.reading} onclick={hold} />
		<Save
			disabled={!points.length && !rec}
			items={[
				{ text: 'The curve (CSV)', save },
				...(rec ? [{ text: 'Show the recording', save: () => void goto(`/recordings/${rec.id}`) }] : [])
			]}
		/>
	{/snippet}
</Instrument>

<NameDialog
	bind:open={naming}
	title="Record the multimeter"
	button="Start"
	save={async (name) => {
		await meters.startRecording({ name });
		toast.success('Recording. You can close the browser.');
	}}
>
	It takes {view.interval ? `a reading every ${interval(view.interval)}` : 'every reading, about two a second'}, until you stop it, also with
	the browser closed. The kind of measurement and the interval stay as they are meanwhile.
</NameDialog>

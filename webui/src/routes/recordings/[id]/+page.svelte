<script lang="ts">
	import { timestampDate } from '@bufbuild/protobuf/wkt';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { errorText, meters } from '#lib/api.js';
	import Key from '#lib/bench/Key.svelte';
	import Strip from '#lib/bench/Strip.svelte';
	import LineChart from '#lib/components/LineChart.svelte';
	import { csv, download, fileName } from '#lib/download.js';
	import { when } from '#lib/format.js';
	import { RecordingState, type Recording } from '#lib/gen/messwerk/v1/meter_pb.js';
	import { gapOf, interval, look, recordingStates, summary, toPoints, type Point } from '#lib/meter/meter.js';
	import PointsTable from '#lib/meter/PointsTable.svelte';
	import Changes from '#lib/recordings/Changes.svelte';
	import { duration, si } from '#lib/units.js';

	const id = $derived(page.params.id!);
	let recording = $state.raw<Recording>();
	let points = $state.raw<Point[]>([]);
	let error = $state('');
	let table = $state(false);

	const running = $derived(recording?.state === RecordingState.RUNNING);
	const unit = $derived(recording ? look(recording.function).unit : '');
	const from = $derived(recording ? timestampDate(recording.startedAt!).getTime() : 0);
	const to = $derived(Math.max(recording?.endedAt ? timestampDate(recording.endedAt).getTime() : 0, points.at(-1)?.t ?? 0, from + 1000));
	const numbers = $derived(summary(points));
	const condition = $derived(recording && recordingStates[recording.state]);

	async function load(id: string) {
		try {
			const r = await meters.getRecording({ id });
			points = toPoints(r.points);
			recording = r.recording;
			error = '';
		} catch (err) {
			error = errorText(err);
		}
	}
	$effect(() => {
		const wanted = id;
		void load(wanted);
		const again = setInterval(() => running && !document.hidden && load(wanted), 5000);
		return () => clearInterval(again);
	});
	const save = () =>
		download(
			fileName(recording!.name, 'csv', new Date(from)),
			csv(['time', 'seconds', `value_${unit}`], points.map((p) => [new Date(p.t).toISOString(), (p.t - from) / 1000, p.v ?? 'OL']))
		);
</script>

<svelte:head><title>{recording?.name ?? 'Recording'} · messwerk</title></svelte:head>

<div class="flex h-full flex-col">
	<Strip name={recording?.name ?? 'Recording'} back="/recordings" />
	{#if error}<p class="px-3 py-3 text-stop" role="alert">{error}</p>{/if}
	{#if recording}
		<p class="shrink-0 bg-strip px-3 pb-2 text-muted-foreground">
			<span class={condition!.ink}>{condition!.label}</span>, {look(recording.function).label}, {when(recording.startedAt)},
			{duration((to - from) / 1000)}, {points.length} points{recording.intervalSeconds ? `, every ${interval(recording.intervalSeconds)}` : ''}
		</p>
		<div class="min-h-0 flex-1 bg-screen {table ? 'overflow-y-auto' : ''}">
			{#if table}
				<PointsTable {points} {unit} most={2000} />
			{:else}
				<LineChart fill {points} {unit} {from} {to} elapsed gap={gapOf(recording.intervalSeconds)} label="{look(recording.function).label} over time" />
			{/if}
		</div>
		<dl class="flex shrink-0 justify-between bg-strip px-3 py-2 text-[0.9375rem]">
			{#each [['min', numbers?.min], ['mean', numbers?.mean], ['max', numbers?.max]] as const as [name, v] (name)}
				<div class="flex gap-1.5">
					<dt class="text-muted-foreground">{name}</dt>
					<dd class="font-semibold">{si(v ?? NaN, unit, 4)}</dd>
				</div>
			{/each}
		</dl>
		<div class="flex shrink-0 gap-1.5 p-2.5 flat:p-1.5">
			<Key wide value="CSV" label="Save as CSV" disabled={!points.length} onclick={save} />
			<Key wide value={table ? 'Curve' : 'Table'} onclick={() => (table = !table)} />
			<Changes
				what="recording"
				name={recording.name}
				{running}
				rename={async (name) => {
					recording = (await meters.renameRecording({ id, version: recording!.version, name })).recording;
				}}
				stop={async () => {
					recording = (await meters.stopRecording({ id })).recording;
				}}
				remove={async () => {
					await meters.deleteRecording({ id, version: recording!.version });
					await goto('/recordings');
				}}
			/>
		</div>
	{/if}
</div>

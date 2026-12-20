<script lang="ts">
	import { timestampDate } from '@bufbuild/protobuf/wkt';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { errorText, videos } from '#lib/api.js';
	import Key from '#lib/bench/Key.svelte';
	import Strip from '#lib/bench/Strip.svelte';
	import { when } from '#lib/format.js';
	import { VideoRecordingState, type Video } from '#lib/gen/messwerk/v1/video_pb.js';
	import Changes from '#lib/recordings/Changes.svelte';
	import { bytes, duration } from '#lib/units.js';
	import { ends, recordingStates, shapeOf } from '#lib/video/video.js';

	const id = $derived(page.params.id!);
	let video = $state.raw<Video>();
	let error = $state('');
	let unplayable = $state(false);

	const running = $derived(video?.state === VideoRecordingState.RUNNING);
	const length = $derived(
		video?.endedAt ? (timestampDate(video.endedAt).getTime() - timestampDate(video.startedAt!).getTime()) / 1000 : 0
	);
	const condition = $derived(video && recordingStates[video.state]);

	async function load(id: string) {
		try {
			video = (await videos.getVideo({ id })).video!;
			error = '';
		} catch (err) {
			error = errorText(err);
		}
	}
	$effect(() => {
		const wanted = id;
		void load(wanted);
		const again = setInterval(() => running && !document.hidden && load(wanted), 2000);
		return () => clearInterval(again);
	});
</script>

<svelte:head><title>{video?.name ?? 'Video'} · messwerk</title></svelte:head>

<div class="flex h-full flex-col">
	<Strip name={video?.name ?? 'Video'} back="/recordings/video" />
	{#if error}<p class="px-3 py-3 text-stop" role="alert">{error}</p>{/if}
	{#if video}
		<p class="shrink-0 bg-strip px-3 pb-2 text-muted-foreground">
			<span class={condition!.ink}>{condition!.label}</span>, {when(video.startedAt)}{running ? '' : `, ${duration(length)}`}, {bytes(
				Number(video.size)
			)}, {video.source}
		</p>
		<div class="relative min-h-0 flex-1 bg-black [container-type:size]">
			<div class="absolute inset-0 grid place-items-center">
				{#if running}
					<p class="max-w-sm p-6 text-center text-balance text-muted-foreground">
						It is still being recorded. The live picture is on the page <a class="text-foreground underline" href="/video">Video</a>.
					</p>
				{:else}
					{@const shape = shapeOf(video.setup!)}
					<!-- svelte-ignore a11y_media_has_caption -->
					<video
						controls
						playsinline
						preload="metadata"
						src="/media/video/{video.id}"
						style="aspect-ratio: {shape}; width: min(100cqw, calc(100cqh * {shape}))"
						onerror={() => (unplayable = true)}
					></video>
				{/if}
			</div>
		</div>
		{#if unplayable || ends[video.end] || video.state === VideoRecordingState.INTERRUPTED}
			<div class="shrink-0 bg-strip px-3 py-2 text-muted-foreground">
				{#if unplayable}<p class="text-warning">This browser cannot play the video, or it is empty.</p>{/if}
				{#if ends[video.end]}<p>{ends[video.end]}</p>{/if}
				{#if video.state === VideoRecordingState.INTERRUPTED}
					<p>The service stopped while it was recorded. Everything up to then is there.</p>
				{/if}
			</div>
		{/if}
		<div class="flex shrink-0 gap-1.5 p-2.5 flat:p-1.5">
			<Key wide size="flex-2" value="Download" disabled={running} onclick={() => (location.href = `/media/video/${id}?download`)} />
			<Changes
				what="video"
				name={video.name}
				{running}
				rename={async (name) => {
					video = (await videos.renameVideo({ id, version: video!.version, name })).video;
				}}
				stop={async () => {
					video = (await videos.stopVideo({ id })).video;
				}}
				remove={async () => {
					await videos.deleteVideo({ id, version: video!.version });
					await goto('/recordings/video');
				}}
			/>
		</div>
	{/if}
</div>

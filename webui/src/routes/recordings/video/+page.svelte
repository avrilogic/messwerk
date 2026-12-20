<script lang="ts">
	import { timestampDate } from '@bufbuild/protobuf/wkt';
	import { videos } from '#lib/api.js';
	import { when } from '#lib/format.js';
	import type { Video } from '#lib/gen/messwerk/v1/video_pb.js';
	import List from '#lib/recordings/List.svelte';
	import { bytes, duration } from '#lib/units.js';
	import { recordingStates } from '#lib/video/video.js';

	const load = async (pageToken: string) => {
		const r = await videos.listVideos({ pageToken });
		return { list: r.videos, next: r.nextPageToken };
	};
	const line = (v: Video) => ({
		id: v.id,
		href: `/recordings/video/${v.id}`,
		name: v.name,
		state: recordingStates[v.state].label,
		ink: recordingStates[v.state].ink,
		details: [
			when(v.startedAt),
			v.endedAt ? duration((timestampDate(v.endedAt).getTime() - timestampDate(v.startedAt!).getTime()) / 1000) : '',
			bytes(Number(v.size)),
			v.source
		]
	});
</script>

<svelte:head><title>Videos · messwerk</title></svelte:head>

<List kind="video" {load} {line}>
	{#snippet empty()}
		No videos yet. Record one on the page <a class="text-foreground underline" href="/video">Video</a>; it goes on while the browser is
		closed.
	{/snippet}
</List>

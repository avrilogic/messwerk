<script lang="ts">
	import { meters } from '#lib/api.js';
	import { when } from '#lib/format.js';
	import type { Recording } from '#lib/gen/messwerk/v1/meter_pb.js';
	import { look, recordingStates } from '#lib/meter/meter.js';
	import List from '#lib/recordings/List.svelte';

	const load = async (pageToken: string) => {
		const r = await meters.listRecordings({ pageToken });
		return { list: r.recordings, next: r.nextPageToken };
	};
	const line = (r: Recording) => ({
		id: r.id,
		href: `/recordings/${r.id}`,
		name: r.name,
		state: recordingStates[r.state].label,
		ink: recordingStates[r.state].ink,
		details: [when(r.startedAt), look(r.function).label, `${r.points} points`]
	});
</script>

<svelte:head><title>Recordings · messwerk</title></svelte:head>

<List kind="meter" {load} {line}>
	{#snippet empty()}
		No recordings yet. Start one on the page of the <a class="text-foreground underline" href="/meter">multimeter</a>; it goes on while
		the browser is closed.
	{/snippet}
</List>

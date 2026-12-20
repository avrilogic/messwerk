<script lang="ts">
	// When a recording ends by itself.
	import { create } from '@bufbuild/protobuf';
	import { durationFromMs } from '@bufbuild/protobuf/wkt';
	import { toast } from 'svelte-sonner';
	import { errorText, videos } from '#lib/api.js';
	import Keys from '#lib/bench/Keys.svelte';
	import Pick from '#lib/bench/Pick.svelte';
	import { VideoRuleSchema, type VideoRule, type VideoState } from '#lib/gen/messwerk/v1/video_pb.js';
	import { duration } from '#lib/units.js';
	import { changes, seconds, span, withValue } from './video.js';

	let { state }: { state: VideoState } = $props();
	const rule = $derived(state.rule!);
	const still = $derived(seconds(rule.still));
	const longest = $derived(seconds(rule.longest));
	const calm = $derived(seconds(state.still));

	async function change(how: Partial<{ still: number; changes: VideoRule['changes']; longest: number }>) {
		const next = { still, changes: rule.changes, longest, ...how };
		const time = (s: number) => (s ? durationFromMs(s * 1000) : undefined);
		try {
			await videos.setVideoRule({
				device: state.device,
				rule: create(VideoRuleSchema, { changes: next.changes, still: time(next.still), longest: time(next.longest) })
			});
		} catch (err) {
			toast.error(errorText(err));
		}
	}
	const times = (list: number[], value: number) => withValue(list, value).map((s) => ({ value: s, label: span(s) }));
</script>

<Keys title="Stop by itself" across={3}>
	<Pick name="Still picture" options={times([0, 10, 30, 60, 120, 300, 600], still)} value={still} onchange={(v) => change({ still: v })} />
	<Pick
		name="Changes"
		options={changes.map((c) => ({ value: c.value, label: c.label }))}
		value={rule.changes}
		onchange={(v) => change({ changes: v })}
	/>
	<Pick
		name="At the latest"
		options={times([0, 1800, 3600, 7200, 10800, 14400, 18000, 28800], longest)}
		value={longest}
		onchange={(v) => change({ longest: v })}
	/>
</Keys>
<div class="grid gap-1.5 px-0.5 pt-1">
	<div class="flex justify-between gap-2">
		<span class="text-muted-foreground">Movement</span>
		<span>{state.live ? (calm >= 5 ? `still for ${duration(calm)}` : 'changing') : '–'}</span>
	</div>
	<div
		class="h-2.5 border border-edge bg-strip"
		role="meter"
		aria-label="Movement; full means that the picture changed"
		aria-valuenow={Math.round(Math.min(state.movement, 1) * 100)}
		aria-valuemin="0"
		aria-valuemax="100"
	>
		<div class="h-full {state.movement >= 1 ? 'bg-go' : 'bg-foreground'}" style="width: {state.live ? Math.min(state.movement, 1) * 100 : 0}%"></div>
	</div>
	<p class="text-muted-foreground">
		{still
			? `A recording stops when nothing has moved for ${span(still)}, such as at the end of a tape. “Changes” says how large a movement has to be.`
			: 'A recording goes on until somebody stops it.'}
	</p>
</div>

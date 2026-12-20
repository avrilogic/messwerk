<script lang="ts">
	import { timestampDate } from '@bufbuild/protobuf/wkt';
	import { toast } from 'svelte-sonner';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Operate from '#lib/access/Operate.svelte';
	import { errorText, videos } from '#lib/api.js';
	import { bench } from '#lib/bench/bench.svelte.js';
	import Box from '#lib/bench/Box.svelte';
	import Instrument from '#lib/bench/Instrument.svelte';
	import Key from '#lib/bench/Key.svelte';
	import { download, fileName } from '#lib/download.js';
	import NameDialog from '#lib/recordings/NameDialog.svelte';
	import { bytes, duration } from '#lib/units.js';
	import DeviceKeys from '#lib/video/DeviceKeys.svelte';
	import LivePicture from '#lib/video/LivePicture.svelte';
	import PictureKeys from '#lib/video/PictureKeys.svelte';
	import { Listener } from '#lib/video/sound.svelte.js';
	import SoundKeys from '#lib/video/SoundKeys.svelte';
	import StopKeys from '#lib/video/StopKeys.svelte';
	import { VideoView } from '#lib/video/video.svelte.js';
	import { lasts, rateText, seconds, shapeOf, span } from '#lib/video/video.js';

	const view = new VideoView();
	const asked = $derived(page.url.searchParams.get('device') ?? '');
	// Without a wish: the first device, and another one if that is pulled out.
	let first = $state('');
	$effect(() => {
		if (view.devices.length && !view.devices.some((d) => d.id === first)) first = view.devices[0]!.id;
	});
	const device = $derived(asked || first);
	$effect(() => view.follow(device));

	let chosen = $state<'device' | 'picture' | 'stop' | 'sound'>('device');
	const s = $derived(view.state);
	const rec = $derived(s?.recording);
	const source = $derived(view.devices.find((d) => d.id === device));
	const shape = $derived(s?.setup ? shapeOf(s.setup) : 4 / 3);
	const rate = $derived(rateText(Math.round((s?.rate ?? 0) * 10) / 10));
	const slow = $derived(!!s?.live && s.rate > 0 && !!s.setup && s.rate < 0.85 * s.setup.rate);
	const still = $derived(seconds(s?.rule?.still));
	const longest = $derived(seconds(s?.rule?.longest));
	const calm = $derived(seconds(s?.still));
	const card = $derived(s?.setup?.card ? (view.cards.find((c) => c.id === s.setup!.card)?.name ?? 'Away') : 'None');
	const since = $derived(rec ? Math.max(0, (bench.now - timestampDate(rec.startedAt!).getTime()) / 1000) : 0);
	const left = $derived(rec ? lasts(view.free, Number(rec.size), since) : '');

	const ears = new Listener();
	$effect(() => {
		void device;
		return () => ears.stop();
	});
	const listen = () => (ears.on ? ears.stop() : void ears.start(device, () => toast.error('The sound ended.')));

	let naming = $state(false);
	let stopping = $state(false);
	async function stop() {
		const { id, name } = rec!;
		stopping = true;
		try {
			await videos.stopVideo({ id });
			toast.success(`“${name}” is finished`, { action: { label: 'Show', onClick: () => void goto(`/recordings/video/${id}`) } });
		} catch (err) {
			toast.error(errorText(err));
		} finally {
			stopping = false;
		}
	}

	let screenOf = $state<HTMLElement>();
	async function photo() {
		try {
			const res = await fetch(`/media/photo/${encodeURIComponent(device)}`, { cache: 'no-store' });
			if (!res.ok) throw new Error(await res.text());
			let picture = await res.blob();
			if (s!.setup!.shape) {
				// The pixels of a TV picture are not square, those of a file are.
				const raw = await createImageBitmap(picture);
				const canvas = document.createElement('canvas');
				[canvas.width, canvas.height] = [Math.round(raw.height * shape), raw.height];
				canvas.getContext('2d')!.drawImage(raw, 0, 0, canvas.width, canvas.height);
				picture = (await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/jpeg', 0.95))) ?? picture;
			}
			download(fileName(source?.name ?? 'photo', 'jpg'), picture);
		} catch (err) {
			toast.error(errorText(err));
		}
	}
</script>

<svelte:head><title>{rec ? `● ${rec.name}` : 'Video'} · messwerk</title></svelte:head>

<Instrument
	name="Video"
	state={!s ? '' : stopping || s.saving ? 'Saving…' : rec ? 'Recording' : s.live ? 'Live' : ''}
	tone={rec ? 'stop' : 'go'}
	info={s?.live ? `${s.setup!.width} × ${s.setup!.height}${s.rate ? `, ${rate}/s` : ''}` : ''}
	problem={view.problem}
>
	{#snippet screen()}
		<!-- The picture keeps its shape and fills what there is. -->
		<div bind:this={screenOf} class="absolute inset-0 grid place-items-center bg-black [container-type:size]">
			{#if s}
				<div style="width: min(100cqw, calc(100cqh * {shape}))">
					<LivePicture {device} live={s.live} {shape} recording={!!rec} />
				</div>
			{/if}
			{#if view.known && !view.devices.length && !s?.live}
				<div class="absolute inset-0 grid place-content-center gap-2 p-6 text-center">
					<p class="text-base font-semibold">No video device is plugged in</p>
					<p class="max-w-sm text-balance text-muted-foreground">
						Plug a USB camera, a microscope or a video grabber into the computer that runs messwerk. It appears here by itself.
					</p>
				</div>
			{:else if s && !s.live}
				<p class="absolute inset-0 grid place-content-center p-6 text-center text-balance text-muted-foreground" role="status">
					{s.pluggedIn ? s.problem || 'Opening the device…' : 'This device is not plugged in. Plug it in and it goes on by itself.'}
				</p>
			{/if}
			{#if rec || slow || s?.lost}
				<div class="absolute inset-x-0 bottom-0 bg-screen/80 px-3 py-1.5">
					{#if slow}
						<p class="text-warning">
							Only {rate} of {rateText(s!.setup!.rate)} pictures a second arrive. The connection may be too slow for this size;
							{(view.options?.formats.length ?? 0) > 1 ? 'take a smaller one or a compressed format.' : 'take a smaller one.'}
						</p>
					{/if}
					{#if s?.lost}
						<p class="text-warning">{s.lost} pictures are missing in this recording; the computer was too slow for them.</p>
					{/if}
					{#if rec}
						<div class="flex items-baseline gap-4 text-[0.9375rem]">
							<span class="font-semibold text-stop">{duration(since)}</span>
							<a class="hidden max-w-64 truncate hover:underline sm:inline" href="/recordings/video/{rec.id}">{rec.name}</a>
							<span>{bytes(Number(rec.size))}</span>
							{#if left}<span class="hidden text-muted-foreground sm:inline">room for {left} more</span>{/if}
							{#if still}
								<span class="ml-auto">{calm >= 5 ? `still for ${duration(calm)} of ${duration(still)}` : 'moving'}</span>
							{/if}
						</div>
					{/if}
				</div>
			{/if}
		</div>
	{/snippet}
	{#snippet boxes()}
		<Box
			name="Device"
			value={source?.name ?? (device ? 'Away' : 'None')}
			more={s?.setup?.width ? `${s.setup.width} × ${s.setup.height}` : ''}
			chosen={chosen === 'device'}
			onclick={() => (chosen = 'device')}
		/>
		<Box name="Picture" value="Adjust" chosen={chosen === 'picture'} onclick={() => (chosen = 'picture')} />
		<Box
			name="Stop after"
			value={still ? `${span(still)} still` : longest ? span(longest) : 'Never'}
			more={still && longest ? `or ${span(longest)}` : ''}
			colour="var(--trigger)"
			chosen={chosen === 'stop'}
			onclick={() => (chosen = 'stop')}
		/>
		<Box name="Sound" value={card} more={ears.on ? 'playing' : ''} chosen={chosen === 'sound'} onclick={() => (chosen = 'sound')} />
	{/snippet}
	{#snippet panel()}
		{#if s}
			{#if chosen === 'device'}
				<DeviceKeys {view} {device} />
			{:else if chosen === 'picture'}
				<Operate><PictureKeys device={s.device} live={s.live} controls={view.options?.controls ?? []} /></Operate>
			{:else if chosen === 'stop'}
				<Operate><StopKeys state={s} /></Operate>
			{:else}
				<SoundKeys {view} {ears} {listen} />
			{/if}
		{:else if view.known}
			<p class="px-0.5 text-muted-foreground">What a device offers appears here when it is plugged in.</p>
		{/if}
	{/snippet}
	{#snippet actions()}
		<Operate>
			{#if rec}
				<Key wide size="flex-2" value="Stop recording" tone="stop" busy={stopping || !!s?.saving} onclick={stop} />
			{:else}
				<Key wide size="flex-2" value="Record…" disabled={!s?.live} onclick={() => (naming = true)} />
			{/if}
		</Operate>
		<Key wide value="Photo" disabled={!s?.live} onclick={photo} />
		<Key wide value="Full" label="Full screen" disabled={!s?.live} onclick={() => void screenOf?.requestFullscreen?.()} />
	{/snippet}
</Instrument>

<NameDialog
	bind:open={naming}
	title="Record the video"
	button="Start"
	save={async (name) => {
		await videos.startVideo({ device, name });
		toast.success('Recording. You can close the browser.');
	}}
>
	It also goes on with the browser closed,
	{still ? `until the picture has not changed for ${span(still)}` : 'until you stop it'}{longest ? `, at most ${span(longest)}` : ''}.
	{s?.setup?.card ? '' : 'There is no sound: none is chosen under “Sound”.'}
</NameDialog>

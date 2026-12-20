<script lang="ts">
	// Which device, and what it is told to send, with the choices it has itself.
	import { toast } from 'svelte-sonner';
	import { goto } from '$app/navigation';
	import Operate from '#lib/access/Operate.svelte';
	import { errorText } from '#lib/api.js';
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Pick from '#lib/bench/Pick.svelte';
	import type { VideoSetup } from '#lib/gen/messwerk/v1/video_pb.js';
	import { rateText } from './video.js';
	import type { VideoView } from './video.svelte.js';

	let { view, device }: { view: VideoView; device: string } = $props();
	const setup = $derived(view.state!.setup!);
	const options = $derived(view.options);
	const format = $derived(options?.formats.find((f) => f.code === setup.format));
	const sizes = $derived.by(() => {
		const list = format?.sizes.map((s) => [s.width, s.height] as const) ?? [];
		const there = list.some(([w, h]) => w === setup.width && h === setup.height);
		return there ? list : [[setup.width, setup.height] as const, ...list];
	});
	const rates = $derived(format?.sizes.find((s) => s.width === setup.width && s.height === setup.height)?.rates ?? []);

	let busy = $state(false);
	const recording = $derived(!!view.state!.recording);
	const disabled = $derived(busy || recording);

	async function change(how: (s: VideoSetup) => void) {
		busy = true;
		try {
			await view.configure(how);
		} catch (err) {
			toast.error(errorText(err));
		} finally {
			busy = false;
		}
	}
</script>

<Keys title="Device" across={1}>
	<Pick
		name="Device"
		options={[
			...(view.devices.some((d) => d.id === device) ? [] : [{ value: device, label: 'Not plugged in' }]),
			...view.devices.map((d) => ({ value: d.id, label: `${d.recording ? '● ' : ''}${d.name}` }))
		]}
		value={device}
		onchange={(id) => void goto(`/video?device=${encodeURIComponent(id)}`, { replaceState: true })}
	/>
</Keys>
{#if setup.width}
	<Operate>
		<Keys across={3}>
			{#if (options?.inputs.length ?? 0) > 1}
				<Pick
					name="Input"
					{disabled}
					options={options!.inputs.map((i) => ({ value: i.index, label: i.name }))}
					value={setup.input}
					onchange={(v) => change((s) => (s.input = v))}
				/>
			{/if}
			{#if options?.standards.length}
				<Pick
					name="TV standard"
					{disabled}
					options={options.standards.map((s) => ({ value: s, label: s }))}
					value={setup.standard}
					onchange={(v) => change((s) => (s.standard = v))}
				/>
			{/if}
			{#if (options?.formats.length ?? 0) > 1}
				<Pick
					name="Format"
					{disabled}
					options={options!.formats.map((f) => ({ value: f.code, label: f.name }))}
					value={setup.format}
					onchange={(v) => change((s) => (s.format = v))}
				/>
			{/if}
			<Pick
				name="Size"
				{disabled}
				options={sizes.map(([w, h]) => ({ value: `${w}x${h}`, label: `${w}×${h}` }))}
				value="{setup.width}x{setup.height}"
				onchange={(v) =>
					change((s) => {
						const [w, h] = v.split('x').map(Number);
						s.width = w!;
						s.height = h!;
					})}
			/>
			{#if rates.length > 1}
				<Pick
					name="Pictures / s"
					{disabled}
					options={[...(rates.includes(setup.rate) ? [] : [setup.rate]), ...rates].map((r) => ({ value: r, label: rateText(r) }))}
					value={setup.rate}
					onchange={(v) => change((s) => (s.rate = v))}
				/>
			{/if}
			<Pick
				name="Shape"
				{disabled}
				options={[
					{ value: '4:3', label: '4:3' },
					{ value: '16:9', label: '16:9' },
					{ value: '', label: 'As sent' }
				]}
				value={setup.shape}
				onchange={(v) => change((s) => (s.shape = v))}
			/>
			<Key
				name="Lines"
				value={setup.interlaced ? 'Interlaced' : 'Whole'}
				label={setup.interlaced ? 'Interlaced, like TV and video tapes' : 'Whole pictures, like a computer camera'}
				{disabled}
				onclick={() => change((s) => (s.interlaced = !s.interlaced))}
			/>
		</Keys>
	</Operate>
	<p class="px-0.5 text-muted-foreground">{recording ? 'Fixed while it records.' : 'Kept for this device, wherever it is plugged in.'}</p>
{/if}

<script lang="ts">
	// Brightness and whatever else the driver offers.
	import { toast } from 'svelte-sonner';
	import { SvelteMap } from 'svelte/reactivity';
	import { errorText, videos } from '#lib/api.js';
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Pick from '#lib/bench/Pick.svelte';
	import Turn from '#lib/bench/Turn.svelte';
	import { ofNumber } from '#lib/bench/turning.js';
	import { VideoControlKind, type VideoControl } from '#lib/gen/messwerk/v1/video_pb.js';

	let { device, live, controls }: { device: string; live: boolean; controls: VideoControl[] } = $props();

	// What was just moved here is newer than what comes in. While one value is
	// on its way only the newest of the others waits.
	const wanted = new SvelteMap<number, number>();
	let sending = false;
	async function set(control: number, value: number) {
		wanted.set(control, value);
		if (sending) return;
		sending = true;
		try {
			for (let next; (next = [...wanted][0]); ) {
				const [control, value] = next;
				await videos.setVideoControl({ device, control, value });
				if (wanted.get(control) === value) wanted.delete(control);
			}
		} catch (err) {
			wanted.clear();
			toast.error(errorText(err));
		} finally {
			sending = false;
		}
	}
	async function reset() {
		try {
			await videos.resetVideoControls({ device });
		} catch (err) {
			toast.error(errorText(err));
		}
	}
	const value = (c: VideoControl) => wanted.get(c.id) ?? c.value;
	const off = (c: VideoControl) => !live || c.inactive;
	const changed = $derived(controls.some((c) => c.kind !== VideoControlKind.BUTTON && c.value !== c.default));

	const turned = $derived(controls.filter((c) => c.kind === VideoControlKind.SLIDER));
	let chosen = $state<number>();
	const c = $derived(turned.find((c) => c.id === chosen) ?? turned.find((c) => !c.inactive) ?? turned[0]);
	// Forty steps from one end to the other, so that holding a key is not endless.
	const step = (c: VideoControl) => {
		const least = Math.max(c.step, 1);
		return Math.max(least, Math.round((c.max - c.min) / 40 / least) * least);
	};
</script>

{#if !controls.length}
	<p class="px-0.5 text-muted-foreground">This device has nothing to set for the picture.</p>
{/if}
{#if c}
	<Turn turning={ofNumber(c.name, { value: value(c), min: c.min, max: c.max, step: step(c) }, String, (v) => set(c.id, Math.round(v)))} disabled={off(c)} />
{/if}
<Keys title="Picture" across={3}>
	{#each controls as x (x.id)}
		{#if x.kind === VideoControlKind.SLIDER}
			<Key name={x.name} value={String(value(x))} pressed={x.id === c?.id} disabled={off(x)} onclick={() => (chosen = x.id)} />
		{:else if x.kind === VideoControlKind.SWITCH}
			<Key name={x.name} value={value(x) ? 'On' : 'Off'} disabled={off(x)} onclick={() => set(x.id, value(x) ? 0 : 1)} />
		{:else if x.kind === VideoControlKind.MENU}
			<Pick
				name={x.name}
				options={x.choices.map((o) => ({ value: o.value, label: o.name }))}
				value={value(x)}
				disabled={off(x)}
				onchange={(v) => set(x.id, v)}
			/>
		{:else if x.kind === VideoControlKind.BUTTON}
			<Key value={x.name} disabled={off(x)} onclick={() => set(x.id, 1)} />
		{/if}
	{/each}
	{#if controls.length}<Key name="All of it" value="Normal" label="Set everything back to normal" disabled={!live || !changed} onclick={reset} />{/if}
</Keys>

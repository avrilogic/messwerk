<script lang="ts">
	import { toast } from 'svelte-sonner';
	import Operate from '#lib/access/Operate.svelte';
	import { errorText } from '#lib/api.js';
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Pick from '#lib/bench/Pick.svelte';
	import type { Listener } from './sound.svelte.js';
	import type { VideoView } from './video.svelte.js';

	let { view, ears, listen }: { view: VideoView; ears: Listener; listen: () => void } = $props();
	const s = $derived(view.state!);
	const card = $derived(s.setup!.card);
	let busy = $state(false);

	async function choose(card: string) {
		busy = true;
		try {
			await view.configure((s) => (s.card = card));
		} catch (err) {
			toast.error(errorText(err));
		} finally {
			busy = false;
		}
	}
</script>

<Keys title="Sound" across={2}>
	<Operate>
		<Pick
			name="From"
			disabled={busy || !!s.recording}
			options={[
				{ value: '', label: 'None' },
				...view.cards.map((c) => ({ value: c.id, label: c.name })),
				...(card && !view.cards.some((c) => c.id === card) ? [{ value: card, label: 'Not plugged in' }] : [])
			]}
			value={card}
			onchange={choose}
		/>
	</Operate>
	<Key name="Listen here" value={ears.on ? 'On' : 'Off'} pressed={ears.on} disabled={!card || !s.live} onclick={listen} />
</Keys>
{#if s.soundProblem}
	<p class="px-0.5 text-warning">{s.soundProblem}</p>
{:else if card}
	<div class="grid gap-1.5 px-0.5 pt-1">
		<span class="text-muted-foreground">Loudness</span>
		<div
			class="h-2.5 border border-edge bg-strip"
			role="meter"
			aria-label="Loudness"
			aria-valuenow={Math.round(Math.sqrt(s.level) * 100)}
			aria-valuemin="0"
			aria-valuemax="100"
		>
			<div class="h-full {s.level > 0.9 ? 'bg-stop' : 'bg-go'}" style="width: {Math.sqrt(s.level) * 100}%"></div>
		</div>
	</div>
{:else}
	<p class="px-0.5 text-muted-foreground">A video grabber brings a sound card along; choose it to record its sound too.</p>
{/if}

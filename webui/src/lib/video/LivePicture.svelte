<script lang="ts">
	// The live picture: JPEGs one after the other in one <img>.
	let { device, live, shape, recording }: { device: string; live: boolean; shape: number; recording: boolean } = $props();

	let img = $state<HTMLImageElement>();
	let hidden = $state(false);
	let again = $state(0);

	$effect(() => {
		if (!img || !live || hidden) return;
		void again;
		const i = img;
		i.src = `/media/live/${encodeURIComponent(device)}?${Date.now()}`;
		// Taking the <img> away does not end its request; another address does.
		return () => (i.src = 'data:,');
	});
	function broken() {
		if (live && !hidden) setTimeout(() => again++, 1000);
	}
</script>

<svelte:document onvisibilitychange={() => (hidden = document.hidden)} />

<img
	bind:this={img}
	alt="Live picture{recording ? ', being recorded' : ''}"
	class="block max-h-full max-w-full object-fill"
	style="aspect-ratio: {shape}; width: 100%"
	class:invisible={!live}
	onerror={broken}
/>

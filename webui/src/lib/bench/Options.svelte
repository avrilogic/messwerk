<script lang="ts">
	// The open list of a Pick or a Turn; its values are the places in `texts`.
	import * as Select from '#lib/components/ui/select/index.js';

	let { texts }: { texts: string[] } = $props();
</script>

<Select.Content class="max-h-[min(var(--bits-select-content-available-height),24rem)] ring-key-light">
	<!-- High enough for a finger, closer together beside the screen. -->
	{#each texts as text, i (i)}<Select.Item value={String(i)} label={text} class="py-2.5 text-base wide:py-1.5 flat:py-2" />{/each}
</Select.Content>

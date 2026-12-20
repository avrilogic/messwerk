<script lang="ts">
	// Keys side by side on a phone, one below the other beside the screen.
	import type { Snippet } from 'svelte';

	let {
		title = '',
		across = 4,
		beside = 1,
		children
	}: {
		/** A heading, which only the column beside the screen shows. */
		title?: string;
		/** How many fit into a row. */
		across?: number;
		/** How many, when the keys are beside the screen. */
		beside?: number;
		children: Snippet;
	} = $props();
</script>

{#if title}<h2 class="mt-1 hidden px-0.5 text-base font-semibold wide:block flat:hidden">{title}</h2>{/if}
<div
	class="grid shrink-0 grid-cols-[repeat(var(--across),minmax(0,1fr))] gap-1.5 wide:grid-cols-[repeat(var(--beside),minmax(0,1fr))] flat:gap-1"
	style="--across: {across}; --beside: {beside}"
>
	{@render children()}
</div>

<script lang="ts">
	// The front of an instrument. On a phone everything lies below the screen,
	// with the keys for the thumb at the bottom; on a computer, and on a phone
	// held across, the keys are at the right.
	import type { Snippet } from 'svelte';
	import Strip from './Strip.svelte';

	let {
		name,
		state,
		tone,
		info,
		hint,
		problem = '',
		screen,
		values,
		boxes,
		panel,
		actions
	}: {
		name: string;
		/** What it does, in a word or two. */
		state: string;
		tone?: 'go' | 'stop' | 'calm';
		info?: string;
		/** Which keys of a keyboard it knows. */
		hint?: string;
		/** Why it cannot be used. */
		problem?: string;
		screen: Snippet;
		/** What was measured, as text. */
		values?: Snippet;
		/** What can be chosen to be set. */
		boxes: Snippet;
		/** The keys for what is chosen. */
		panel: Snippet;
		/** What is always at hand, such as Run. */
		actions: Snippet;
	} = $props();
</script>

<div
	class="flex h-full flex-col overflow-y-auto wide:grid wide:grid-cols-[minmax(0,1fr)_19rem] wide:overflow-hidden flat:grid-cols-[minmax(0,1fr)_16rem]"
>
	<div class="flex flex-1 flex-col wide:min-h-0 wide:border-r wide:border-edge">
		<Strip {name} {state} {tone} {info} {hint} />
		{#if problem}
			<p class="border-b border-edge bg-card px-3 py-2 text-warning" role="status">{problem}</p>
		{/if}
		<div class="relative min-h-40 flex-1 bg-screen flat:min-h-0">{@render screen()}</div>
		{#if values}<div class="bg-strip flat:hidden">{@render values()}</div>{/if}
		<div class="grid auto-cols-fr grid-flow-col gap-px border-y border-edge bg-edge">{@render boxes()}</div>
	</div>
	<div class="flex shrink-0 flex-col gap-1.5 p-2.5 wide:min-h-0 wide:flex-col-reverse flat:p-1.5">
		<div class="flex h-44 flex-col gap-1.5 overflow-y-auto wide:h-auto wide:min-h-0 wide:flex-1" role="group" aria-label="Settings">
			{@render panel()}
		</div>
		<div class="flex gap-1.5">{@render actions()}</div>
	</div>
</div>

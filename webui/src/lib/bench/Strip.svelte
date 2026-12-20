<script lang="ts">
	// The line at the top of every page.
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import Lock from '@lucide/svelte/icons/lock';
	import LockOpen from '@lucide/svelte/icons/lock-open';
	import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal';
	import { toast } from 'svelte-sonner';
	import { access } from '#lib/access/access.svelte.js';
	import { errorText, gate } from '#lib/api.js';

	let {
		name,
		state = '',
		tone = 'calm',
		info = '',
		hint = '',
		back
	}: {
		name: string;
		state?: string;
		tone?: 'go' | 'stop' | 'calm';
		info?: string;
		hint?: string;
		/** Where the page belongs to. */
		back?: string;
	} = $props();

	const inks = { go: 'text-go', stop: 'text-stop', calm: 'text-foreground' };
	const key = 'grid h-10 w-11 shrink-0 place-items-center outline-none focus-visible:ring-2 focus-visible:ring-inset [&_svg]:size-4.5';

	async function lock() {
		try {
			await gate.signOut({});
			access.set(await gate.getAccess({}));
		} catch (err) {
			toast.error(errorText(err));
		}
	}
</script>

<header class="flex h-10 shrink-0 items-center gap-3.5 bg-strip pl-3 flat:h-8">
	{#if back}
		<a href={back} aria-label="Back" class="-ml-3 {key}"><ChevronLeft /></a>
	{/if}
	<h1 class="truncate font-semibold {back ? '-ml-3.5 min-w-0' : 'shrink-0'}">{name}</h1>
	{#if state}<span class="shrink-0 font-semibold {inks[tone]}" role="status">{state}</span>{/if}
	{#if info}<span class="min-w-0 truncate text-muted-foreground">{info}</span>{/if}
	<div class="ml-auto flex items-center">
		{#if hint}<span class="mr-3 hidden truncate text-muted-foreground xl:inline">{hint}</span>{/if}
		{#if access.demo}<span class="mr-2 shrink-0 text-warning" title="The devices are simulated">Demo</span>{/if}
		{#if access.passwordSet && access.mayOperate}
			<button class={key} title="Only watch from now on" aria-label="Only watch from now on" onclick={lock}><LockOpen /></button>
		{:else if access.passwordSet}
			<button
				class="{key} w-auto grid-flow-col gap-1.5 px-2.5 font-semibold text-warning"
				title="You may watch. Enter the password to operate."
				onclick={() => (access.asking = true)}><Lock /> Unlock</button
			>
		{/if}
		<a href="/settings" class={key} title="Settings" aria-label="Settings"><SlidersHorizontal /></a>
	</div>
</header>

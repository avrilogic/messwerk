<script lang="ts" generics="T">
	// Everything that was recorded, newest first, in two lines each.
	import type { Snippet } from 'svelte';
	import { errorText } from '#lib/api.js';
	import Box from '#lib/bench/Box.svelte';
	import Key from '#lib/bench/Key.svelte';
	import Strip from '#lib/bench/Strip.svelte';
	import { goto } from '$app/navigation';

	interface Line {
		id: string;
		href: string;
		name: string;
		state: string;
		ink: string;
		details: string[];
	}
	let {
		kind,
		load,
		line,
		empty
	}: {
		kind: 'meter' | 'video';
		load: (pageToken: string) => Promise<{ list: T[]; next: string }>;
		line: (item: T) => Line;
		/** Shown without any. */
		empty: Snippet;
	} = $props();

	let rows = $state.raw<T[]>([]);
	let next = $state('');
	let loaded = $state(false);
	let error = $state('');

	async function more(pageToken: string) {
		try {
			const page = await load(pageToken);
			rows = pageToken ? [...rows, ...page.list] : page.list;
			next = page.next;
			error = '';
			loaded = true;
		} catch (err) {
			error = errorText(err);
		}
	}
	$effect(() => void more(''));
</script>

<div class="flex h-full flex-col">
	<Strip name="Saved" />
	<div class="grid shrink-0 grid-cols-2 gap-px border-b border-edge bg-edge lg:grid-cols-[repeat(2,14rem)_1fr]">
		<Box name="Curves" value="Multimeter" chosen={kind === 'meter'} onclick={() => void goto('/recordings')} />
		<Box name="Films" value="Video" chosen={kind === 'video'} onclick={() => void goto('/recordings/video')} />
		<div class="hidden bg-card lg:block"></div>
	</div>
	<div class="min-h-0 flex-1 overflow-y-auto">
		{#if error}<p class="px-3 py-3 text-stop" role="alert">{error}</p>{/if}
		{#if rows.length}
			<ul>
				{#each rows.map(line) as r (r.id)}
					<li class="border-b border-edge">
						<a
							href={r.href}
							class="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 border-b border-card px-3 py-2.5 outline-none hover:bg-card focus-visible:ring-2 focus-visible:ring-inset"
						>
							<span class="truncate text-base font-semibold">{r.name}</span>
							<span class="self-center {r.ink}">{r.state}</span>
							<span class="col-span-2 truncate text-muted-foreground">{r.details.filter(Boolean).join('  ·  ')}</span>
						</a>
					</li>
				{/each}
			</ul>
			{#if next}
				<div class="mx-auto flex max-w-64 p-3"><Key wide value="Show more" onclick={() => more(next)} /></div>
			{/if}
		{:else if loaded}
			<p class="mx-auto max-w-md px-6 py-16 text-center text-base text-balance text-muted-foreground">{@render empty()}</p>
		{/if}
	</div>
</div>

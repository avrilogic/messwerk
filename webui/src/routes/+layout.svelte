<script lang="ts">
	import '../app.css';
	import { onMount } from 'svelte';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import { access } from '#lib/access/access.svelte.js';
	import UnlockDialog from '#lib/access/UnlockDialog.svelte';
	import { errorText, gate } from '#lib/api.js';
	import { bench } from '#lib/bench/bench.svelte.js';
	import Key from '#lib/bench/Key.svelte';
	import Nav from '#lib/bench/Nav.svelte';

	let { children } = $props();
	let failed = $state('');

	async function load() {
		failed = '';
		try {
			access.set(await gate.getAccess({}));
		} catch (err) {
			failed = errorText(err);
		}
	}
	onMount(() => void load());
	$effect(() => (access.loaded ? bench.follow() : undefined));
</script>

<Toaster position="top-center" richColors />

{#if failed}
	<div class="grid h-dvh place-content-center gap-4 p-8 text-center">
		<p class="text-muted-foreground">{failed}</p>
		<Key value="Try again" onclick={load} />
	</div>
{:else if access.loaded}
	<div class="flex h-dvh flex-col pr-[env(safe-area-inset-right)] pl-[env(safe-area-inset-left)]">
		<main class="min-h-0 flex-1">{@render children()}</main>
		<Nav />
	</div>
	<UnlockDialog />
{/if}

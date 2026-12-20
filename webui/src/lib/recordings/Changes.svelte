<script lang="ts">
	// The keys that rename, stop and delete a recording.
	import { toast } from 'svelte-sonner';
	import Operate from '#lib/access/Operate.svelte';
	import { errorText } from '#lib/api.js';
	import Key from '#lib/bench/Key.svelte';
	import * as AlertDialog from '#lib/components/ui/alert-dialog/index.js';
	import { buttonVariants } from '#lib/components/ui/button/index.js';
	import NameDialog from './NameDialog.svelte';

	let {
		what,
		name,
		running,
		rename,
		stop,
		remove
	}: {
		/** "recording" or "video". */
		what: string;
		name: string;
		running: boolean;
		rename: (name: string) => Promise<unknown>;
		stop: () => Promise<unknown>;
		remove: () => Promise<unknown>;
	} = $props();

	let naming = $state(false);
	let asking = $state(false);
	let busy = $state(false);
	async function act(call: () => Promise<unknown>) {
		busy = true;
		try {
			await call();
		} catch (err) {
			toast.error(errorText(err));
		} finally {
			busy = false;
		}
	}
</script>

<Operate>
	<Key wide value="Rename…" {busy} onclick={() => (naming = true)} />
	{#if running}
		<Key wide value="Stop" tone="stop" {busy} onclick={() => act(stop)} />
	{:else}
		<Key wide value="Delete…" {busy} onclick={() => (asking = true)} />
	{/if}
</Operate>

<NameDialog bind:open={naming} title="Rename the {what}" button="Rename" {name} save={rename} />

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Delete “{name}”?</AlertDialog.Title>
			<AlertDialog.Description>It cannot be brought back.</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Keep it</AlertDialog.Cancel>
			<AlertDialog.Action class={buttonVariants({ variant: 'destructive' })} onclick={() => act(remove)}>Delete</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>

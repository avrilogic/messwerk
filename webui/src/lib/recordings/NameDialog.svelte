<script lang="ts">
	// Asks for the name of a recording, to start it or to change it.
	import type { Snippet } from 'svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import FormField from '#lib/components/FormField.svelte';
	import { createForm } from '#lib/form.js';
	import { recordingName } from './schema.js';

	let {
		open = $bindable(),
		title,
		button,
		name = '',
		save,
		children
	}: {
		open: boolean;
		title: string;
		button: string;
		/** The present one. */
		name?: string;
		save: (name: string) => Promise<unknown>;
		children?: Snippet;
	} = $props();

	const { form, errors, submitting, enhance, reset } = createForm(recordingName, { name: '' }, async ({ name }) => {
		await save(name);
		open = false;
	});
	$effect(() => {
		if (open) reset({ newState: { name } });
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content>
		<form class="grid gap-4" method="POST" novalidate use:enhance>
			<Dialog.Header>
				<Dialog.Title>{title}</Dialog.Title>
				{#if children}<Dialog.Description>{@render children()}</Dialog.Description>{/if}
			</Dialog.Header>
			<FormField label="Name" errors={$errors.name}>
				{#snippet children(attrs)}<Input {...attrs} name="name" maxlength={120} bind:value={$form.name} />{/snippet}
			</FormField>
			<Dialog.Footer><Button type="submit" size="lg" disabled={$submitting}>{button}</Button></Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

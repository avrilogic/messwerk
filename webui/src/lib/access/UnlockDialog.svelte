<script lang="ts">
	// Asks for the password, when somebody who may only watch wants to operate.
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import FormField from '#lib/components/FormField.svelte';
	import { gate } from '#lib/api.js';
	import { createForm } from '#lib/form.js';
	import { access } from './access.svelte.js';
	import { unlock } from './schema.js';

	let error = $state('');
	const { form, errors, submitting, enhance } = createForm(
		unlock,
		{ password: '' },
		async ({ password }) => {
			error = '';
			await gate.signIn({ password });
			access.set(await gate.getAccess({}));
			access.asking = false;
		},
		{ reset: true, failed: (message) => (error = message) }
	);
</script>

<Dialog.Root bind:open={access.asking} onOpenChange={() => (error = '')}>
	<Dialog.Content class="sm:max-w-sm">
		<form class="grid gap-4" method="POST" novalidate use:enhance>
			<Dialog.Header>
				<Dialog.Title>Operate the bench</Dialog.Title>
				<Dialog.Description>Watching needs no password, operating does.</Dialog.Description>
			</Dialog.Header>
			{#if error}
				<Alert.Root variant="destructive"><Alert.Description>{error}</Alert.Description></Alert.Root>
			{/if}
			<!-- The only field a password manager may fill (no-fill.ts). -->
			<FormField label="Password" errors={$errors.password}>
				{#snippet children(attrs)}
					<Input type="password" name="password" autocomplete="current-password" bind:value={$form.password} {...attrs} />
				{/snippet}
			</FormField>
			<Dialog.Footer><Button type="submit" disabled={$submitting}>Unlock</Button></Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

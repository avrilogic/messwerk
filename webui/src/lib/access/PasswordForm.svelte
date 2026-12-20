<script lang="ts">
	import { toast } from 'svelte-sonner';
	import * as AlertDialog from '#lib/components/ui/alert-dialog/index.js';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import FormField from '#lib/components/FormField.svelte';
	import { errorText, gate } from '#lib/api.js';
	import { createForm } from '#lib/form.js';
	import { access } from './access.svelte.js';
	import { newPassword } from './schema.js';

	const { form, errors, submitting, enhance } = createForm(
		newPassword,
		{ password: '' },
		async ({ password }) => {
			await gate.setPassword({ password });
			access.set(await gate.getAccess({}));
			toast.success('Password saved. Every other browser may only watch now.');
		},
		{ reset: true }
	);
	async function remove() {
		try {
			await gate.setPassword({});
			access.set(await gate.getAccess({}));
			toast.success('The password is gone. Everybody on the network may operate.');
		} catch (err) {
			toast.error(errorText(err));
		}
	}
</script>

<p class="text-base text-pretty text-muted-foreground">
	{#if access.passwordSet}
		Everybody on the network may watch; operating needs the password.
	{:else}
		There is none: everybody on the network may watch and operate. With a password, operating needs it and everybody
		else may only watch.
	{/if}
</p>
{#if access.mayOperate}
	<form class="grid max-w-sm gap-4" method="POST" novalidate use:enhance>
		<FormField label="New password (at least 8 characters)" errors={$errors.password}>
			{#snippet children(attrs)}
				<Input type="password" name="password" bind:value={$form.password} {...attrs} />
			{/snippet}
		</FormField>
		<div class="flex flex-wrap gap-2">
			<Button type="submit" disabled={$submitting}>{access.passwordSet ? 'Change password' : 'Set password'}</Button>
			{#if access.passwordSet}
				<AlertDialog.Root>
					<AlertDialog.Trigger class={buttonVariants({ variant: 'ghost' })}>Remove password</AlertDialog.Trigger>
					<AlertDialog.Content>
						<AlertDialog.Header>
							<AlertDialog.Title>Remove the password?</AlertDialog.Title>
							<AlertDialog.Description>
								Then everybody on the network may operate the instruments and delete recordings.
							</AlertDialog.Description>
						</AlertDialog.Header>
						<AlertDialog.Footer>
							<AlertDialog.Cancel>Keep it</AlertDialog.Cancel>
							<AlertDialog.Action onclick={remove}>Remove</AlertDialog.Action>
						</AlertDialog.Footer>
					</AlertDialog.Content>
				</AlertDialog.Root>
			{/if}
		</div>
	</form>
{:else}
	<Button variant="outline" onclick={() => (access.asking = true)}>Enter the password</Button>
{/if}

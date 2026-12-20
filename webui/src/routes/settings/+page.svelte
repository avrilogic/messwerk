<script lang="ts">
	import Copy from '@lucide/svelte/icons/copy';
	import { toast } from 'svelte-sonner';
	import { access } from '#lib/access/access.svelte.js';
	import PasswordForm from '#lib/access/PasswordForm.svelte';
	import Strip from '#lib/bench/Strip.svelte';
	import { Button } from '#lib/components/ui/button/index.js';

	const address = $derived(`${location.origin}/mcp`);
	const command = $derived(
		`claude mcp add --transport http messwerk ${address}${access.passwordSet ? ' --header "Authorization: Bearer <password>"' : ''}`
	);
	async function copy() {
		try {
			// Without HTTPS browsers have no clipboard for pages.
			if (navigator.clipboard) await navigator.clipboard.writeText(command);
			else {
				getSelection()?.selectAllChildren(line!);
				document.execCommand('copy');
			}
			toast.success('Copied');
		} catch {
			toast.error('The browser does not allow copying. Mark the line and copy it yourself.');
		}
	}
	let line = $state<HTMLElement>();
</script>

<svelte:head><title>Settings · messwerk</title></svelte:head>

<div class="flex h-full flex-col">
	<Strip name="Settings" />
	<div class="min-h-0 flex-1 overflow-y-auto">
		<div class="grid max-w-2xl gap-8 p-4 lg:p-6">
			<section class="grid gap-3">
				<h2 class="text-lg/6 font-semibold">Password</h2>
				<PasswordForm />
			</section>
			<section class="grid gap-3 border-t border-border pt-6">
				<h2 class="text-lg/6 font-semibold">Agents</h2>
				<p class="text-base text-pretty text-muted-foreground">
					Claude Code and other programs that speak MCP can use the instruments too: read the meter, look at the scope, take photos, and
					capture and decode with the logic analyzer. This adds it to Claude Code:
				</p>
				<div class="flex items-stretch gap-1.5">
					<code
						bind:this={line}
						class="min-w-0 flex-1 rounded-sm border border-edge bg-screen px-3 py-2.5 font-mono text-sm break-words">{command}</code
					>
					<Button variant="outline" class="h-auto" aria-label="Copy" title="Copy" onclick={copy}><Copy /></Button>
				</div>
				<p class="text-base text-pretty text-muted-foreground">
					{access.passwordSet
						? 'Without the password an agent may only read, like everybody else.'
						: 'There is no password, so agents may also operate the instruments.'}
				</p>
			</section>
		</div>
	</div>
</div>

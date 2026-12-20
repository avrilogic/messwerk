<script lang="ts">
	// A key with a value on it. Beside the screen it is a line of its own.
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';
	import { keyLook } from './look.js';

	let {
		name = '',
		value,
		label,
		pressed,
		tone,
		wide = false,
		size = '',
		disabled = false,
		busy = false,
		href,
		onclick,
		children
	}: {
		/** What the value is of. */
		name?: string;
		value: string;
		/** What screen readers say and the mouse shows, if the key does not say it all. */
		label?: string;
		/** For a key that stays down. */
		pressed?: boolean;
		tone?: 'go' | 'stop';
		/** For the row at the bottom: high, and not a line of its own. */
		wide?: boolean;
		/** How much of that row it takes, e.g. "flex-2". */
		size?: string;
		disabled?: boolean;
		busy?: boolean;
		href?: string;
		onclick?: () => void;
		children?: Snippet;
	} = $props();
	const tones = { go: 'border-t-edge bg-go text-primary-foreground hover:bg-go', stop: 'border-t-edge bg-stop text-primary-foreground hover:bg-stop' };
	const look = $derived(cn(keyLook(wide), wide && size, tone && tones[tone]));
</script>

{#snippet face()}
	{#if name}<span class="max-w-full truncate text-xs/4 opacity-75 wide:text-sm/5">{name}</span>{/if}
	<span class="max-w-full truncate text-base/5 font-semibold">{value}</span>
	{@render children?.()}
{/snippet}

{#if href}
	<a {href} class={look} aria-label={label} title={label}>{@render face()}</a>
{:else}
	<button
		type="button"
		class={look}
		aria-label={label ?? (name ? `${name}: ${value}` : undefined)}
		title={label}
		aria-pressed={pressed}
		aria-busy={busy || undefined}
		disabled={disabled || busy}
		{onclick}>{@render face()}</button
	>
{/if}

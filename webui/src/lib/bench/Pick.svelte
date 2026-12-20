<script lang="ts" generics="T extends string | number">
	// A key that opens a list to choose from.
	import { noFill } from '#lib/no-fill.js';
	import { cn } from '#lib/utils.js';
	import { keyLook } from './look.js';

	let {
		name,
		options,
		value,
		onchange,
		disabled = false
	}: {
		name: string;
		options: { value: T; label: string }[];
		value: T;
		onchange: (v: T) => void;
		disabled?: boolean;
	} = $props();
	const i = $derived(options.findIndex((o) => o.value === value));
</script>

<!-- The list lies over the key without being seen: so it is the browser's own,
     which every phone shows in its best way. -->
<div class={cn(keyLook(false), 'has-disabled:pointer-events-none has-disabled:opacity-45 has-focus-visible:ring-2 has-focus-visible:ring-ring')}>
	<span class="max-w-full truncate text-xs/4 opacity-75 wide:text-sm/5">{name}</span>
	<span class="max-w-full truncate text-base/5 font-semibold">{options[i]?.label ?? '–'}</span>
	<select
		aria-label={name}
		class="absolute inset-0 size-full cursor-pointer appearance-none bg-popover text-base opacity-0"
		{disabled}
		{...noFill()}
		bind:value={() => String(i), (v) => onchange(options[Number(v)]!.value)}
	>
		{#each options as o, n (n)}<option value={String(n)}>{o.label}</option>{/each}
	</select>
</div>

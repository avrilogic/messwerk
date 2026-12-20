<script lang="ts" generics="T extends string | number">
	// A key that opens a list to choose from.
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import { Select } from 'bits-ui';
	import { cn } from '#lib/utils.js';
	import { keyLook } from './look.js';
	import Options from './Options.svelte';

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
	const text = $derived(options[i]?.label ?? '–');
</script>

<Select.Root type="single" {disabled} bind:value={() => String(i), (v) => onchange(options[Number(v)]!.value)}>
	<Select.Trigger class={cn(keyLook(false), 'data-[state=open]:bg-accent')} aria-label="{name}: {text}">
		<span class="max-w-full truncate text-xs/4 opacity-75 wide:text-sm/5">{name}</span>
		<span class="flex max-w-full items-center gap-1 text-base/5 font-semibold">
			<span class="truncate">{text}</span>
			<ChevronDown class="size-3.5 shrink-0 opacity-60" aria-hidden="true" />
		</span>
	</Select.Trigger>
	<Options texts={options.map((o) => o.label)} />
</Select.Root>

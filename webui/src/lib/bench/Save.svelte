<script lang="ts">
	// The key that offers files.
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { cn } from '#lib/utils.js';
	import { keyLook } from './look.js';

	let { items, disabled = false }: { items: { text: string; save: () => void }[]; disabled?: boolean } = $props();
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger class={cn(keyLook(true), 'text-base/5 font-semibold')} {disabled}>Save</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-auto min-w-48">
		{#each items as i (i.text)}<DropdownMenu.Item class="h-11 text-base" onSelect={i.save}>{i.text}</DropdownMenu.Item>{/each}
	</DropdownMenu.Content>
</DropdownMenu.Root>

<script lang="ts">
	// A value that can be chosen; its keys then appear below or at the side.
	let {
		name,
		value,
		more = '',
		colour = 'var(--key-light)',
		chosen,
		onclick
	}: {
		name: string;
		value: string;
		/** Shown where there is room. */
		more?: string;
		/** The line at the top: what the value belongs to. */
		colour?: string;
		chosen: boolean;
		onclick: () => void;
	} = $props();
</script>

<button
	aria-pressed={chosen}
	class="flex h-14.5 min-w-0 flex-col gap-1 border-t-3 bg-card px-2 pt-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset aria-pressed:bg-primary aria-pressed:text-primary-foreground lg:h-16 lg:px-3 flat:h-11 flat:gap-0"
	style="border-top-color: {colour}"
	{onclick}
>
	<span class="w-full truncate text-xs/4 opacity-85">{name}</span>
	<span class="flex w-full items-baseline gap-2.5">
		<span class="truncate text-[1.0625rem]/5 font-semibold lg:text-xl/6">{value}</span>
		{#if more}<span class="hidden truncate lg:inline">{more}</span>{/if}
	</span>
</button>

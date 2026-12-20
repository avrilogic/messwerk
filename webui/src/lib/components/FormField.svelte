<script lang="ts">
	// Label, field and error of one form field, tied together for screen readers.
	import type { Snippet } from 'svelte';
	import * as Field from '#lib/components/ui/field/index.js';

	interface Attrs {
		id: string;
		'aria-invalid': true | undefined;
		'aria-describedby': string | undefined;
	}
	let {
		label,
		errors,
		hideLabel = false,
		class: className,
		children
	}: {
		label: string;
		/** `$errors.<field>` of createForm. */
		errors?: string[];
		/** Only screen readers get the label. */
		hideLabel?: boolean;
		class?: string;
		/** Gets the attributes to spread on the field. */
		children: Snippet<[Attrs]>;
	} = $props();

	const id = $props.id();
	const wrong = $derived(!!errors?.length);
</script>

<Field.Field data-invalid={wrong || undefined} class={className}>
	<Field.Label for={id} class={hideLabel ? 'sr-only' : undefined}>{label}</Field.Label>
	{@render children({ id, 'aria-invalid': wrong || undefined, 'aria-describedby': wrong ? `${id}-error` : undefined })}
	{#if wrong}<Field.Error id="{id}-error" errors={errors!.map((message) => ({ message }))} />{/if}
</Field.Field>

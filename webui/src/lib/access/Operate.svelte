<script lang="ts" module>
	import { getContext, setContext } from 'svelte';

	const key = Symbol('operate');
	/** Whether what surrounds a component lets it be used; for what is no native field. */
	export const usable = () => getContext<(() => boolean) | undefined>(key) ?? (() => true);
</script>

<script lang="ts">
	// Everything in here is switched off for browsers that may only watch.
	import type { Snippet } from 'svelte';
	import { access } from './access.svelte.js';

	let { children }: { children: Snippet } = $props();
	setContext(key, () => access.mayOperate);
</script>

<fieldset class="contents" disabled={!access.mayOperate}>{@render children()}</fieldset>

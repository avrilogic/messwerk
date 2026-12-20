<script lang="ts">
	// A handle at the edge of the screen: drag it, or use the arrow keys.
	import type { Snippet } from 'svelte';

	let {
		label,
		text,
		along,
		at,
		min,
		max,
		value,
		step,
		operable,
		onmove,
		class: className = '',
		children
	}: {
		label: string;
		/** The value as screen readers say it. */
		text: string;
		/** The direction it moves in. */
		along: 'x' | 'y';
		/** Where it is, from 0 to 1. */
		at: number;
		min: number;
		max: number;
		value: number;
		/** What one arrow key changes; up and right are more. */
		step: number;
		/** Without it, it only shows the value. */
		operable: boolean;
		/** Gets the new value, or where the pointer is, from 0 to 1. */
		onmove: (to: { value: number } | { at: number }) => void;
		class?: string;
		children: Snippet;
	} = $props();

	let el: HTMLElement;
	let held = $state(false);

	function drag(e: PointerEvent) {
		if (!held) return;
		const r = el.parentElement!.getBoundingClientRect();
		const p = along === 'x' ? (e.clientX - r.left) / r.width : (e.clientY - r.top) / r.height;
		onmove({ at: Math.max(0, Math.min(1, p)) });
	}
	function key(e: KeyboardEvent) {
		const by = { ArrowUp: 1, ArrowRight: 1, ArrowDown: -1, ArrowLeft: -1, PageUp: 10, PageDown: -10 }[e.key];
		if (!by || !operable) return;
		e.preventDefault();
		onmove({ value: Math.max(min, Math.min(max, value + by * step)) });
	}
	const place = $derived(`${along === 'x' ? 'left' : 'top'}: ${Math.max(0, Math.min(1, at)) * 100}%`);
</script>

<div
	bind:this={el}
	role="slider"
	tabindex={operable ? 0 : -1}
	aria-disabled={!operable}
	aria-label={label}
	aria-valuemin={min}
	aria-valuemax={max}
	aria-valuenow={value}
	aria-valuetext={text}
	aria-orientation={along === 'x' ? 'horizontal' : 'vertical'}
	class="absolute z-10 flex touch-none outline-none select-none focus-visible:ring-2 {held
		? 'cursor-grabbing'
		: operable
			? 'cursor-grab'
			: ''} {className}"
	style={place}
	onkeydown={key}
	onpointerdown={(e) => {
		if (!operable) return;
		held = true;
		el.setPointerCapture(e.pointerId);
	}}
	onpointermove={drag}
	onpointerup={() => (held = false)}
	onpointercancel={() => (held = false)}
>
	{@render children()}
</div>

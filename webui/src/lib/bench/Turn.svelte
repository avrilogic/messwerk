<script lang="ts">
	// The control that turns the chosen value: press − and + (and hold them),
	// pull the wheel between them sideways, or tap it to choose or write.
	import { Select } from 'bits-ui';
	import { tick } from 'svelte';
	import { usable } from '#lib/access/Operate.svelte';
	import { noFill } from '#lib/no-fill.js';
	import Options from './Options.svelte';
	import type { Turning } from './turning.js';

	let { turning, disabled: off = false }: { turning: Turning; disabled?: boolean } = $props();
	const may = usable();
	const disabled = $derived(off || !may());

	const side =
		'grid h-full place-items-center rounded-sm border border-edge border-t-key-light bg-key text-3xl/none font-medium select-none touch-manipulation outline-none hover:bg-accent active:brightness-125 disabled:pointer-events-none disabled:opacity-45 focus-visible:ring-2';

	// Holding a key repeats it, faster after a while.
	let timer: ReturnType<typeof setTimeout> | undefined;
	function hold(by: number) {
		let n = 0;
		const again = () => {
			turning.step(turning.number && n > 15 ? by * 5 : by);
			n++;
			timer = setTimeout(again, n === 1 ? 400 : 90);
		};
		again();
	}
	const release = () => clearTimeout(timer);
	$effect(() => release);
	const press = (by: number) => ({
		onpointerdown: (e: PointerEvent) => {
			if (e.button) return;
			(e.currentTarget as Element).setPointerCapture(e.pointerId);
			hold(by);
		},
		onpointerup: release,
		onpointercancel: release,
		// Without a pointer: the keyboard, or a screen reader.
		onclick: (e: MouseEvent) => {
			if (e.detail === 0) turning.step(by);
		},
		oncontextmenu: (e: Event) => e.preventDefault()
	});

	const notch = 16; // pixels from one value to the next
	let pulled = $state(0);
	let from = 0;
	let moved = false;
	let held = $state(false);

	function pull(e: PointerEvent) {
		if (!held) return;
		pulled = e.clientX - from;
		if (Math.abs(pulled) > 6) moved = true;
		const by = Math.trunc(pulled / notch);
		if (moved && by) {
			turning.step(by);
			from += by * notch;
			pulled -= by * notch;
		}
	}
	function letGo() {
		if (held && !moved) void open();
		held = false;
		pulled = 0;
	}

	let wheel = $state<HTMLElement>();
	let trigger = $state<HTMLElement | null>(null);
	let listing = $state(false);
	let input = $state<HTMLInputElement>();
	let writing = $state(false);
	async function open() {
		if (turning.list) {
			listing = true;
			await tick();
			trigger?.focus(); // it knows the keys of the list
		} else if (turning.number) {
			writing = true;
			await tick();
			input?.select();
		}
	}
	function key(e: KeyboardEvent) {
		const by = { ArrowUp: 1, ArrowRight: 1, ArrowDown: -1, ArrowLeft: -1, PageUp: 5, PageDown: -5 }[e.key];
		if (by) turning.step(by);
		else if (e.key === 'Enter' || e.key === ' ') void open();
		else return;
		e.preventDefault();
		e.stopPropagation();
	}
	// The wheel turns against the hand, like a real one.
	const marks = $derived.by(() => {
		const offset = ((turning.at % 5) + 5) % 5;
		return Array.from({ length: 41 }, (_, i) => ({ x: (i - 20 - offset) * 8 + pulled / 2, long: i % 5 === 0 }));
	});
</script>

<div class="grid h-15 shrink-0 grid-cols-[4.75rem_minmax(0,1fr)_4.75rem] gap-1.5 flat:h-12 flat:grid-cols-[3.5rem_minmax(0,1fr)_3.5rem]">
	<button type="button" class={side} aria-label="{turning.name}: less" disabled={disabled || !turning.less} {...press(-1)}>−</button>
	<div
		class="relative overflow-hidden rounded-sm border border-edge bg-strip outline-none has-focus-visible:ring-2 has-focus-visible:ring-ring {disabled
			? 'opacity-45'
			: ''}"
	>
		{#if writing && turning.number}
			<input
				bind:this={input}
				aria-label={turning.name}
				class="size-full bg-transparent text-center text-2xl font-semibold outline-none"
				inputmode="text"
				{...noFill()}
				value={turning.number.value}
				onkeydown={(e) => {
					e.stopPropagation();
					if (e.key === 'Escape') writing = false;
					if (e.key === 'Enter') e.currentTarget.blur();
				}}
				onblur={(e) => {
					if (writing) turning.number?.write(e.currentTarget.value);
					writing = false;
				}}
			/>
		{:else}
			<div
				bind:this={wheel}
				role="spinbutton"
				tabindex={disabled ? -1 : 0}
				aria-label={turning.name}
				aria-valuenow={turning.at}
				aria-valuetext={turning.text}
				aria-disabled={disabled}
				class="flex size-full touch-pan-y flex-col items-center justify-center gap-0.5 select-none outline-none {disabled
					? 'pointer-events-none'
					: 'cursor-ew-resize'}"
				onkeydown={key}
				onpointerdown={(e) => {
					if (e.button) return;
					// With the list open, a tap only closes it.
					[held, moved, from] = [true, listing, e.clientX];
					e.currentTarget.setPointerCapture(e.pointerId);
				}}
				onpointermove={pull}
				onpointerup={letGo}
				onpointercancel={() => ([held, pulled] = [false, 0])}
			>
				<span class="text-2xl/7 font-semibold whitespace-nowrap">{turning.text}</span>
				<span class="text-xs/4 text-muted-foreground">{turning.name}</span>
			</div>
			<svg class="pointer-events-none absolute bottom-0 left-1/2 flat:hidden h-2 w-80 -translate-x-1/2" viewBox="-160 0 320 8" aria-hidden="true">
				{#each marks as m, i (i)}<path d="M{m.x} {m.long ? 1 : 4}V8" class="stroke-key-light" />{/each}
				<path d="M0 0V8" class="stroke-foreground" stroke-width="2" />
			</svg>
		{/if}
		{#if turning.list}
			<!-- The wheel opens the list; its own key lies below without being seen. -->
			<Select.Root
				type="single"
				{disabled}
				bind:open={listing}
				bind:value={() => String(turning.list!.chosen), (v) => turning.list!.choose(Number(v))}
				onOpenChange={(open) => {
					if (!open) wheel?.focus({ preventScroll: true });
				}}
			>
				<Select.Trigger bind:ref={trigger} tabindex={-1} aria-label={turning.name} class="pointer-events-none absolute inset-0 opacity-0" />
				<Options texts={turning.list.texts} />
			</Select.Root>
		{/if}
	</div>
	<button type="button" class={side} aria-label="{turning.name}: more" disabled={disabled || !turning.more} {...press(1)}>+</button>
</div>

<script lang="ts">
	import type { ScopeFrame, ScopeSettings } from '#lib/gen/messwerk/v1/scope_pb.js';
	import { si } from '#lib/units.js';
	import Marker from './Marker.svelte';
	import {
		at,
		columns,
		draw,
		ground,
		rolls,
		rows,
		screenStart,
		timePerDiv,
		timeToX,
		traceColors,
		triggerColor,
		voltsPerDiv,
		voltsToY
	} from './screen.js';

	let {
		settings,
		frame,
		status,
		operable,
		onchange,
		canvas = $bindable()
	}: {
		settings: ScopeSettings;
		frame: ScopeFrame | undefined;
		status: string;
		/** The handles can be moved. */
		operable: boolean;
		onchange: (how: (s: ScopeSettings) => void) => void;
		canvas?: HTMLCanvasElement;
	} = $props();

	let width = $state(0);
	let height = $state(0);

	$effect(() => {
		const [c, w, h, s, f] = [canvas, width, height, settings, frame];
		if (!c || !w || !h) return;
		const next = requestAnimationFrame(() => {
			const scale = window.devicePixelRatio || 1;
			const [pw, ph] = [Math.round(w * scale), Math.round(h * scale)];
			if (c.width !== pw || c.height !== ph) [c.width, c.height] = [pw, ph];
			const g = c.getContext('2d')!;
			g.setTransform(pw / w, 0, 0, ph / h, 0, 0);
			draw(g, w, h, s, f);
		});
		return () => cancelAnimationFrame(next);
	});

	const shown = $derived([1, 2].filter((ch) => settings.channels[ch - 1]!.on));
	const trigger = $derived(settings.trigger!);
	const triggers = $derived(!rolls(settings) && shown.includes(trigger.source));

	// The pointer, from 0 to 1 across the screen.
	let pointer = $state<number>();
	const read = $derived.by(() => {
		if (pointer === undefined || !frame) return;
		const seconds = screenStart(settings) + pointer * columns * timePerDiv(settings);
		return {
			seconds,
			values: frame.traces
				.filter((t) => shown.includes(t.channel))
				.map((t) => ({ channel: t.channel, span: at(frame, t, seconds) }))
		};
	});

	function level(y: number) {
		const c = settings.channels[trigger.source - 1]!;
		return ((0.5 - y) * rows - c.position) * voltsPerDiv(settings, trigger.source);
	}
	const tag = 'px-1 text-xs/4.5 font-semibold text-primary-foreground';
	const tidy = (v: number, step: number) => Number((Math.round(v / step) * step).toPrecision(9));
</script>

<div class="absolute inset-0" bind:clientWidth={width} bind:clientHeight={height}>
	<div class="absolute inset-0" role="img" aria-label="Screen of the oscilloscope: {status}. The measurements follow as text.">
		<canvas
			bind:this={canvas}
			class="absolute inset-0 size-full touch-pan-y"
			onpointermove={(e) => (pointer = Math.max(0, Math.min(1, e.offsetX / width)))}
			onpointerleave={() => (pointer = undefined)}
		></canvas>
	</div>

	{#if pointer !== undefined && read}
		<div class="pointer-events-none absolute inset-y-0 w-px bg-foreground/50" style="left: {pointer * 100}%"></div>
		<div
			class="pointer-events-none absolute top-4 rounded-sm border border-key-light bg-strip/90 px-2 py-1.5"
			style={pointer > 0.6 ? `right: calc(${(1 - pointer) * 100}% + 10px)` : `left: calc(${pointer * 100}% + 10px)`}
		>
			<div class="text-muted-foreground">{si(read.seconds, 's', 4)}</div>
			{#each read.values as v (v.channel)}
				<div class="flex gap-2 font-semibold">
					<span style="color: {traceColors[v.channel - 1]}">{v.channel}</span>
					{#if !v.span}–{:else if v.span[1] - v.span[0] < voltsPerDiv(settings, v.channel) / 12}{si(
							(v.span[0] + v.span[1]) / 2,
							'V'
						)}{:else}{si(v.span[0], 'V')} … {si(v.span[1], 'V')}{/if}
				</div>
			{/each}
		</div>
	{/if}

	{#each shown as ch (ch)}
		{@const c = settings.channels[ch - 1]!}
		<Marker
			label="Zero line of channel {ch}"
			text="{c.position} fields above the middle"
			along="y"
			at={voltsToY(settings, ch, 0)}
			min={-rows / 2}
			max={rows / 2}
			value={c.position}
			{operable}
			step={0.1}
			class="left-0 h-9 w-8 -translate-y-1/2 items-center justify-start"
			onmove={(to) =>
				onchange((s) => {
					s.channels[ch - 1]!.position = tidy('at' in to ? (0.5 - to.at) * rows : to.value, 0.05);
				})}
		>
			<span class="h-4.5 w-5 {tag} text-left" style="background: {traceColors[ch - 1]}; clip-path: polygon(0 0, 65% 0, 100% 50%, 65% 100%, 0 100%)"
				>{ch}</span
			>
		</Marker>
	{/each}

	{#if triggers}
		<Marker
			label="Trigger level"
			text={si(trigger.level, 'V')}
			along="y"
			at={voltsToY(settings, trigger.source, trigger.level)}
			min={level(1)}
			max={level(0)}
			value={trigger.level}
			{operable}
			step={voltsPerDiv(settings, trigger.source) / 10}
			class="right-0 h-9 w-8 -translate-y-1/2 items-center justify-end"
			onmove={(to) =>
				onchange((s) => {
					s.trigger!.level = tidy('at' in to ? level(to.at) : to.value, voltsPerDiv(s, trigger.source) / 50);
				})}
		>
			<span class="h-4.5 w-5 {tag} text-right" style="background: {triggerColor}; clip-path: polygon(35% 0, 100% 0, 100% 100%, 35% 100%, 0 50%)"
				>T</span
			>
		</Marker>
		<Marker
			label="Trigger position"
			text="{Math.round(trigger.position * 100)} % from the left"
			along="x"
			at={timeToX(settings, 0)}
			min={0}
			max={1}
			value={trigger.position}
			{operable}
			step={0.02}
			class="top-0 h-8 w-9 -translate-x-1/2 items-start justify-center"
			onmove={(to) =>
				onchange((s) => {
					s.trigger!.position = tidy('at' in to ? to.at : to.value, 0.01);
				})}
		>
			<span class="h-3 w-4.5" style="background: {triggerColor}; clip-path: polygon(0 0, 100% 0, 50% 100%)"></span>
		</Marker>
	{/if}
</div>

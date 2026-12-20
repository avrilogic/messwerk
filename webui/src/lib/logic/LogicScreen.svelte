<script lang="ts">
	// The capture. It is pulled sideways with a finger or the mouse, and made
	// larger and smaller with two fingers or the wheel.
	import type { LogicCapture, LogicMessage, LogicWord } from '#lib/gen/messwerk/v1/logic_pb.js';
	import { address, axis, colours, draw, laneHeight, length, move, pulse, secondsAt, wordText, zoom, type Format, type Lane, type Part, type Protocol } from './logic.js';
	import { WaveLoader } from './logic.svelte.js';

	let {
		capture,
		part,
		lanes,
		messages,
		protocol,
		bits,
		format,
		onpart
	}: {
		capture: LogicCapture;
		part: Part;
		lanes: Lane[];
		messages: LogicMessage[];
		protocol: Protocol | '';
		bits: number;
		format: Format;
		onpart: (p: Part) => void;
	} = $props();

	const loader = new WaveLoader();
	let canvas = $state<HTMLCanvasElement>();
	let width = $state(0);
	let room = $state(0);
	const words = $derived(!protocol ? 0 : protocol === 'spi' && messages.some((m) => m.wordsIn.length && m.words.length) ? 2 : 1);
	// Many channels on a small screen: the lanes keep their height, and the
	// screen scrolls.
	const height = $derived(Math.max(room, axis + words * 30 + lanes.length * 22));

	$effect(() => {
		if (width) loader.load(capture, part, width);
	});

	function label(w: LogicWord, first: boolean, line: number) {
		if (protocol === 'i2c' && first) return { text: address(w, true), colour: w.refused ? colours.wrong : colours.address };
		return { text: wordText(w.value, bits, format), colour: w.problem ? colours.wrong : colours.words[line]! };
	}

	$effect(() => {
		const g = canvas?.getContext('2d');
		if (!g || !width || !height) return;
		const picture = { capture, part, waves: loader.waves, lanes, messages, words, label };
		const ratio = window.devicePixelRatio || 1;
		const [w, h] = [Math.round(width * ratio), Math.round(height * ratio)];
		const frame = requestAnimationFrame(() => {
			if (g.canvas.width !== w || g.canvas.height !== h) [g.canvas.width, g.canvas.height] = [w, h];
			g.setTransform(ratio, 0, 0, ratio, 0, 0);
			draw(g, width, height, picture);
		});
		return () => cancelAnimationFrame(frame);
	});

	const samples = $derived(capture.samples);
	const fingers = new Map<number, number>();
	let pointer = $state<{ x: number; y: number }>();
	let pulling = $state(false);

	function down(e: PointerEvent) {
		if (e.button) return;
		(e.currentTarget as Element).setPointerCapture(e.pointerId);
		fingers.set(e.pointerId, e.offsetX);
	}
	function moved(e: PointerEvent) {
		pointer = { x: e.offsetX, y: e.offsetY };
		const before = fingers.get(e.pointerId);
		if (before === undefined) return;
		const other = [...fingers].find(([id]) => id !== e.pointerId)?.[1];
		fingers.set(e.pointerId, e.offsetX);
		const size = part.to - part.from;
		if (other === undefined) {
			pulling = true;
			if (e.offsetX !== before) onpart(move(part, ((before - e.offsetX) / width) * size, samples));
			return;
		}
		// Two fingers: what lies under the other one stays there.
		const [was, is] = [before - other, e.offsetX - other];
		if (Math.abs(is) > 20 && is * was > 0) onpart(zoom(part, was / is, other / width, samples));
	}
	function up(e: PointerEvent) {
		fingers.delete(e.pointerId);
		pulling = false;
		if (e.pointerType !== 'mouse') pointer = undefined;
	}
	// Svelte listens passively; the page must not scroll or zoom here.
	$effect(() => {
		const el = canvas;
		const wheel = (e: WheelEvent) => {
			if (e.shiftKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) {
				onpart(move(part, ((e.deltaX || e.deltaY) / width) * (part.to - part.from), samples));
			} else onpart(zoom(part, 1.0015 ** e.deltaY, e.offsetX / width, samples));
			e.preventDefault();
		};
		el?.addEventListener('wheel', wheel, { passive: false });
		return () => el?.removeEventListener('wheel', wheel);
	});

	// What is under the mouse.
	const read = $derived.by(() => {
		if (!pointer || pulling) return;
		const sample = part.from + (pointer.x / width) * (part.to - part.from);
		const lane = lanes[Math.floor(pointer.y / laneHeight(height, lanes.length, words))];
		const p = lane && loader.waves && pulse(loader.waves, lane.channel, sample);
		const rate = capture.settings!.rate;
		const wide = p?.from !== undefined && p.to !== undefined ? (p.to - p.from) / rate : 0;
		const period = wide && p?.next !== undefined ? (p.next - p.from!) / rate : 0;
		return { at: length(secondsAt(capture, sample)), lane, wide, period };
	});
</script>

<div class="absolute inset-0 overflow-x-hidden overflow-y-auto" bind:clientWidth={width} bind:clientHeight={room}>
	<div class="relative" style="height: {height}px">
		<canvas
			bind:this={canvas}
			class="absolute inset-0 size-full touch-pan-y {pulling ? 'cursor-grabbing' : 'cursor-crosshair'}"
			aria-label="The captured channels. What was decoded follows as a list."
			onpointerdown={down}
			onpointermove={moved}
			onpointerup={up}
			onpointercancel={up}
			onpointerleave={() => (pointer = undefined)}
		></canvas>
		{#if pointer && read}
			<div class="pointer-events-none absolute top-0 w-px bg-foreground/50" style="left: {pointer.x}px; bottom: {axis}px"></div>
			<div
				class="pointer-events-none absolute z-10 rounded-sm border border-key-light bg-strip/90 px-2 py-1.5 whitespace-nowrap"
				style="top: {Math.min(pointer.y + 14, height - 90)}px; {pointer.x > width * 0.6 ? `right: ${width - pointer.x + 12}px` : `left: ${pointer.x + 12}px`}"
			>
				<div class="text-muted-foreground">{read.at}</div>
				{#if read.wide}<div class="font-semibold">{read.lane!.channel}: {length(read.wide)} wide</div>{/if}
				{#if read.period}<div>{length(read.period)} period</div>{/if}
			</div>
		{/if}
	</div>
</div>

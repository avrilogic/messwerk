<script lang="ts">
	// What was decoded, a line for every message. Only the lines that can be
	// seen exist.
	import type { LogicCapture, LogicMessage } from '#lib/gen/messwerk/v1/logic_pb.js';
	import { length, line, secondsAt, type Format, type Part, type Protocol } from './logic.js';

	let {
		messages,
		capture,
		protocol,
		bits,
		format,
		part,
		onjump
	}: {
		messages: LogicMessage[];
		capture: LogicCapture;
		protocol: Protocol;
		bits: number;
		format: Format;
		part: Part;
		onjump: (m: LogicMessage) => void;
	} = $props();

	const row = 28;
	let top = $state(0);
	let height = $state(0);
	const first = $derived(Math.max(0, Math.floor(top / row) - 4));
	const shown = $derived(messages.slice(first, first + Math.ceil(height / row) + 8));
</script>

<div class="h-28 overflow-y-auto lg:h-42" bind:clientHeight={height} onscroll={(e) => (top = e.currentTarget.scrollTop)}>
	<ol class="relative" style="height: {messages.length * row}px" aria-label="Messages">
		{#each shown as m, i (first + i)}
			{@const l = line(m, protocol, bits, format)}
			{@const seen = m.start < part.to && m.end > part.from}
			<li class="absolute inset-x-0" style="top: {(first + i) * row}px">
				<button
					class="flex h-7 w-full items-center gap-4 px-3 text-left text-[0.9375rem] whitespace-nowrap outline-none hover:bg-card focus-visible:ring-2 focus-visible:ring-inset {seen
						? ''
						: 'opacity-75'}"
					onclick={() => onjump(m)}
				>
					<span class="w-20 shrink-0 text-muted-foreground">{length(secondsAt(capture, m.start))}</span>
					<span class="w-18 shrink-0 font-semibold">{l.who}</span>
					<span class="truncate">{l.what}</span>
					{#if l.wrong}<span class="ml-auto shrink-0 text-stop">{l.wrong}</span>{/if}
				</button>
			</li>
		{/each}
	</ol>
</div>

<script lang="ts">
	// How to read the capture. Everybody may choose that for themselves.
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Pick from '#lib/bench/Pick.svelte';
	import { round } from '#lib/units.js';
	import { frames, type Decoder } from './decoder.svelte.js';
	import { channelsOf, formats, type Format, type Protocol } from './logic.js';

	let { decoder, channels, baud }: { decoder: Decoder; channels: number; baud: number } = $props();
	const c = $derived(decoder.choice);
	const lines = $derived(channelsOf(channels).map((ch) => ({ value: ch, label: String(ch) })));
	const optional = $derived([{ value: -1, label: 'None' }, ...lines]);
	const protocols: [Protocol | '', string][] = [
		['', 'Off'],
		['uart', 'UART'],
		['i2c', 'I²C'],
		['spi', 'SPI']
	];
	const speeds = [0, 1200, 2400, 4800, 9600, 19200, 38400, 57600, 74880, 115200, 230400, 250000, 460800, 500000, 921600, 1e6, 2e6, 3e6];
</script>

<Keys title="Decode" beside={4}>
	{#each protocols as [id, name] (id)}
		<Key value={name} pressed={c.protocol === id} onclick={() => decoder.change((c) => (c.protocol = id))} />
	{/each}
</Keys>
{#if c.protocol}
	<Keys>
		{#if c.protocol === 'uart'}
			<Pick name="Line" options={lines} value={c.uart.channel} onchange={(v) => decoder.change((c) => (c.uart.channel = v))} />
			<Pick
				name="Baud"
				options={speeds.map((v) => ({ value: v, label: v ? String(v) : baud ? `Auto ${Math.round(baud)}` : 'Auto' }))}
				value={c.uart.baud}
				onchange={(v) => decoder.change((c) => (c.uart.baud = v))}
			/>
			<Pick
				name="Frame"
				options={Object.keys(frames).map((f) => ({ value: f, label: f }))}
				value={c.uart.frame}
				onchange={(v) => decoder.change((c) => (c.uart.frame = v))}
			/>
			<Key name="Idle level" value={c.uart.invert ? 'Low' : 'High'} onclick={() => decoder.change((c) => (c.uart.invert = !c.uart.invert))} />
		{:else if c.protocol === 'i2c'}
			<Pick name="SCL" options={lines} value={c.i2c.clock} onchange={(v) => decoder.change((c) => (c.i2c.clock = v))} />
			<Pick name="SDA" options={lines} value={c.i2c.data} onchange={(v) => decoder.change((c) => (c.i2c.data = v))} />
		{:else}
			<Pick name="Clock" options={lines} value={c.spi.clock} onchange={(v) => decoder.change((c) => (c.spi.clock = v))} />
			<Pick name="MOSI" options={optional} value={c.spi.out} onchange={(v) => decoder.change((c) => (c.spi.out = v))} />
			<Pick name="MISO" options={optional} value={c.spi.in} onchange={(v) => decoder.change((c) => (c.spi.in = v))} />
			<Pick name="Select" options={optional} value={c.spi.select} onchange={(v) => decoder.change((c) => (c.spi.select = v))} />
			<Pick
				name="Mode"
				options={[0, 1, 2, 3].map((m) => ({ value: m, label: String(m) }))}
				value={c.spi.mode}
				onchange={(v) => decoder.change((c) => (c.spi.mode = v))}
			/>
			<Pick
				name="Word"
				options={[8, 12, 16, 24, 32].map((b) => ({ value: b, label: `${b} bits` }))}
				value={c.spi.bits}
				onchange={(v) => decoder.change((c) => (c.spi.bits = v))}
			/>
			<Key name="Order" value={c.spi.lsbFirst ? 'LSB first' : 'MSB first'} onclick={() => decoder.change((c) => (c.spi.lsbFirst = !c.spi.lsbFirst))} />
			<Key
				name="Selected at"
				value={c.spi.selectHigh ? 'High' : 'Low'}
				disabled={c.spi.select < 0}
				onclick={() => decoder.change((c) => (c.spi.selectHigh = !c.spi.selectHigh))}
			/>
		{/if}
		<Pick
			name="Show"
			options={Object.entries(formats).map(([value, label]) => ({ value: value as Format, label }))}
			value={c.format}
			onchange={(v) => decoder.change((c) => (c.format = v))}
		/>
		<Pick
			name="Leave out"
			options={[0, 50, 100, 250, 500, 1000, 2000].map((v) => ({ value: v, label: v ? `< ${round(v / 1e9, 's')}` : 'Nothing' }))}
			value={c.glitch}
			onchange={(v) => decoder.change((c) => (c.glitch = v))}
		/>
	</Keys>
{:else}
	<p class="px-0.5 text-muted-foreground">Choose a protocol to read the messages on the lines.</p>
{/if}

<script lang="ts">
	// What can be set for a channel.
	import { toast } from 'svelte-sonner';
	import * as AlertDialog from '#lib/components/ui/alert-dialog/index.js';
	import { buttonVariants } from '#lib/components/ui/button/index.js';
	import { errorText, scopes } from '#lib/api.js';
	import Key from '#lib/bench/Key.svelte';
	import Keys from '#lib/bench/Keys.svelte';
	import Turn from '#lib/bench/Turn.svelte';
	import { ofList, ofNumber } from '#lib/bench/turning.js';
	import type { ScopeChannel } from '#lib/gen/messwerk/v1/scope_pb.js';
	import { round } from '#lib/units.js';
	import type { ScopeView } from './scope.svelte.js';
	import { rows } from './screen.js';

	let { view, channel }: { view: ScopeView; channel: number } = $props();
	const c = $derived(view.settings!.channels[channel - 1]!);

	// What the control above the keys turns.
	let turns = $state<'volts' | 'position'>('volts');
	let asking = $state(false);
	let measuring = $state(false);

	function change(how: (c: ScopeChannel) => void) {
		view.change((s) => how(s.channels[channel - 1]!));
	}
	const signed = (v: number) => (v > 0 ? `+${v}` : `${v}`);
	const turning = $derived(
		turns === 'volts'
			? ofList('volts per field', view.voltsPerDiv, c.voltsPerDiv, (v) => round(v * c.probe, 'V'), (v) => change((c) => (c.voltsPerDiv = v)))
			: ofNumber('fields above the middle', { value: c.position, min: -rows / 2, max: rows / 2, step: 0.1 }, signed, (v) =>
					change((c) => (c.position = v))
				)
	);
	async function zero() {
		asking = false;
		measuring = true;
		try {
			await scopes.zeroScope({ channel });
			toast.success(`Zero of channel ${channel} is set`);
		} catch (err) {
			toast.error(errorText(err));
		} finally {
			measuring = false;
		}
	}
</script>

<Turn {turning} disabled={!c.on} />
<Keys title="Channel {channel}">
	<Key name="Channel" value={c.on ? 'On' : 'Off'} onclick={() => change((c) => (c.on = !c.on))} />
	<Key name="Per field" value={round(c.voltsPerDiv * c.probe, 'V')} pressed={turns === 'volts'} disabled={!c.on} onclick={() => (turns = 'volts')} />
	<Key name="Position" value={signed(c.position)} pressed={turns === 'position'} disabled={!c.on} onclick={() => (turns = 'position')} />
	<Key
		name="Probe"
		value="{c.probe}×"
		disabled={!c.on}
		onclick={() => change((c) => (c.probe = { 1: 10, 10: 100 }[c.probe] ?? 1))}
	/>
	<Key
		name="Coupling"
		value={c.ac ? 'AC' : 'DC'}
		label={c.ac ? 'Coupling: AC, without the mean, by calculation' : 'Coupling: DC, the signal as it is'}
		disabled={!c.on}
		onclick={() => change((c) => (c.ac = !c.ac))}
	/>
	<Key name="Invert" value={c.invert ? 'On' : 'Off'} disabled={!c.on} onclick={() => change((c) => (c.invert = !c.invert))} />
	<Key name="Move to" value="Middle" disabled={!c.on || c.position === 0} onclick={() => change((c) => (c.position = 0))} />
	<Key name="Zero" value="Set…" disabled={!c.on || !view.ready} busy={measuring} onclick={() => (asking = true)} />
</Keys>

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Set the zero of channel {channel}?</AlertDialog.Title>
			<AlertDialog.Description>
				Connect the tip of this channel's probe with its own ground clip first. The oscilloscope then measures what it
				shows for zero volts in every range, and remembers it.
			</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action class={buttonVariants()} onclick={zero}>Tip is on ground</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>

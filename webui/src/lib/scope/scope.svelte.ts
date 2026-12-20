import { clone, equals } from '@bufbuild/protobuf';
import { toast } from 'svelte-sonner';
import { errorText, scopes } from '../api.js';
import { follow } from '../follow.js';
import { DeviceState } from '../gen/messwerk/v1/device_pb.js';
import { ScopeSettingsSchema, type ScopeFrame, type ScopeSettings } from '../gen/messwerk/v1/scope_pb.js';

/** The oscilloscope as this page sees it. */
export class ScopeView {
	ready = $state(false);
	/** Why there is nothing to see; empty while everything works. */
	problem = $state('Connecting…');
	settings = $state.raw<ScopeSettings>();
	running = $state(false);
	single = $state(false);
	waiting = $state(false);
	frame = $state.raw<ScopeFrame>();
	voltsPerDiv = $state.raw<number[]>([]);
	timesPerDiv = $state.raw<number[]>([]);

	#changed = false;
	#sending = false;

	/** Follows the instrument; returns a function that ends it. */
	follow() {
		return follow({
			open: (signal) => scopes.watchScope({}, { signal }),
			connected: (ok, err) => {
				if (ok) return;
				this.ready = false;
				this.problem = errorText(err);
			},
			got: (m) => {
				this.ready = m.state === DeviceState.READY;
				this.problem = m.problem;
				this.running = m.running;
				this.single = m.single;
				this.waiting = m.waiting;
				if (m.frame) this.frame = m.frame;
				if (m.voltsPerDiv.length) this.voltsPerDiv = m.voltsPerDiv;
				if (m.timePerDivNs.length) this.timesPerDiv = m.timePerDivNs.map(Number);
				// What was just changed here is newer than what comes in.
				if (this.#sending || !m.settings) return;
				if (!this.settings || !equals(ScopeSettingsSchema, this.settings, m.settings)) this.settings = m.settings;
			}
		});
	}

	/** Changes settings here at once and on the instrument as fast as it goes. */
	change(how: (s: ScopeSettings) => void) {
		if (!this.settings) return;
		const next = clone(ScopeSettingsSchema, this.settings);
		how(next);
		this.settings = next;
		this.#changed = true;
		void this.#send();
	}

	async #send() {
		if (this.#sending) return;
		this.#sending = true;
		try {
			while (this.#changed) {
				this.#changed = false;
				await scopes.setScopeSettings({ settings: this.settings });
			}
		} catch (err) {
			toast.error(errorText(err));
		} finally {
			this.#sending = false;
		}
	}
}

import { clone } from '@bufbuild/protobuf';
import { errorText, videos } from '../api.js';
import { follow } from '../follow.js';
import {
	VideoSetupSchema,
	type SoundCard,
	type VideoDevice,
	type VideoOptions,
	type VideoSetup,
	type VideoState
} from '../gen/messwerk/v1/video_pb.js';

/** The video devices as this page sees them, and one of them in full. */
export class VideoView {
	/** Why the server says nothing; empty while it does. */
	problem = $state('Connecting…');
	/** The list has come. */
	known = $state(false);
	devices = $state.raw<VideoDevice[]>([]);
	cards = $state.raw<SoundCard[]>([]);
	free = $state(0);
	state = $state.raw<VideoState>();
	options = $state.raw<VideoOptions>();

	/** Follows one device, or only the list; returns a function that ends it. */
	follow(device: string) {
		this.state = undefined;
		this.options = undefined;
		return follow({
			open: (signal) => videos.watchVideo({ device }, { signal }),
			connected: (ok, err) => (this.problem = ok ? '' : errorText(err)),
			got: (m) => {
				this.devices = m.devices;
				this.cards = m.cards;
				this.free = Number(m.free);
				this.state = m.state;
				if (m.state?.options) this.options = m.state.options;
				this.known = true;
			}
		});
	}

	/** Changes how the device is used. */
	async configure(how: (s: VideoSetup) => void) {
		const { device, setup } = this.state!;
		const next = clone(VideoSetupSchema, setup!);
		how(next);
		await videos.configureVideo({ device, setup: next });
	}
}

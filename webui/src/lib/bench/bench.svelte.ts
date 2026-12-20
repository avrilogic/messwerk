import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt';
import { benches } from '../api.js';
import { follow } from '../follow.js';
import type { WatchBenchResponse } from '../gen/messwerk/v1/bench_pb.js';

/** What all instruments do, in a few words. The layout follows it. */
class Bench {
	glance = $state.raw<WatchBenchResponse>();
	/** The present time, as long as something is recorded. */
	now = $state(Date.now());

	follow() {
		return follow({
			open: (signal) => benches.watchBench({}, { signal }),
			connected: (ok) => {
				if (!ok) this.glance = undefined;
			},
			got: (m) => (this.glance = m)
		});
	}
	/** Seconds since a time. */
	since(t: Timestamp | undefined): number {
		return t ? (this.now - timestampDate(t).getTime()) / 1000 : 0;
	}
}

export const bench = new Bench();

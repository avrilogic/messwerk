interface Follower<T> {
	open: (signal: AbortSignal) => AsyncIterable<T>;
	got: (message: T) => void;
	/** Whether the stream is there; with what is wrong, if it is not. */
	connected: (ok: boolean, err?: unknown) => void;
}

// The server sends something every five seconds at least.
const silence = 15_000;

/**
 * Keeps a stream open: opens it again when it ends or breaks, and pauses while
 * nobody can see the page. Returns a function that ends it.
 */
export function follow<T>({ open, got, connected }: Follower<T>): () => void {
	let over = false;
	let current: AbortController | undefined;
	let wake = () => {};

	const sleep = (ms: number) =>
		new Promise<void>((done) => {
			const t = setTimeout(done, ms);
			wake = () => {
				clearTimeout(t);
				done();
			};
		});

	async function run() {
		let wait = 500;
		while (!over) {
			if (document.hidden) {
				await sleep(60_000);
				continue;
			}
			const call = (current = new AbortController());
			let watchdog = setTimeout(() => call.abort(), silence);
			let problem: unknown;
			try {
				for await (const message of open(call.signal)) {
					clearTimeout(watchdog);
					watchdog = setTimeout(() => call.abort(), silence);
					wait = 500;
					connected(true);
					got(message);
				}
				wait = 0; // its time was over; go on at once
			} catch (err) {
				problem = err;
			}
			clearTimeout(watchdog);
			if (over || document.hidden) continue;
			if (problem) connected(false, problem);
			await sleep(wait);
			wait = Math.min(Math.max(wait, 500) * 2, 5_000);
		}
	}

	const seen = () => {
		if (document.hidden) current?.abort();
		wake();
	};
	document.addEventListener('visibilitychange', seen);
	void run();
	return () => {
		over = true;
		document.removeEventListener('visibilitychange', seen);
		current?.abort();
		wake();
	};
}

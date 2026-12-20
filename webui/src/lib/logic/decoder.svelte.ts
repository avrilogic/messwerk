import type { MessageInitShape } from '@bufbuild/protobuf';
import { LogicParity, type GetLogicDecodingRequestSchema, type LogicSettings } from '../gen/messwerk/v1/logic_pb.js';
import { colours, type Format, type Lane, type Protocol } from './logic.js';

const key = 'messwerk-decoder';

/** How many data bits, parity and stop bit, as people write it. */
export const frames: Record<string, { bits: number; parity: LogicParity }> = {
	'8N1': { bits: 8, parity: LogicParity.UNSPECIFIED },
	'8E1': { bits: 8, parity: LogicParity.EVEN },
	'8O1': { bits: 8, parity: LogicParity.ODD },
	'7N1': { bits: 7, parity: LogicParity.UNSPECIFIED },
	'7E1': { bits: 7, parity: LogicParity.EVEN },
	'7O1': { bits: 7, parity: LogicParity.ODD },
	'9N1': { bits: 9, parity: LogicParity.UNSPECIFIED }
};

const normal = {
	protocol: '' as Protocol | '',
	format: 'hex' as Format,
	/** Nanoseconds; shorter pulses are left out. */
	glitch: 0,
	uart: { channel: 0, baud: 0, frame: '8N1', invert: false },
	i2c: { clock: 0, data: 1 },
	/** -1 for a line that is not there. */
	spi: { clock: 0, out: 1, in: -1, select: -1, selectHigh: false, mode: 0, bits: 8, lsbFirst: false }
};
export type Choice = typeof normal;

/** How to read a capture: the wish of this browser, which remembers it. */
export class Decoder {
	choice = $state<Choice>(structuredClone(normal));

	constructor() {
		try {
			const kept = JSON.parse(localStorage.getItem(key) ?? '{}');
			const c = this.choice;
			Object.assign(c, kept, {
				uart: { ...c.uart, ...kept.uart },
				i2c: { ...c.i2c, ...kept.i2c },
				spi: { ...c.spi, ...kept.spi }
			});
		} catch {
			// Nothing kept, or storage is blocked.
		}
	}
	change(how: (c: Choice) => void) {
		how(this.choice);
		try {
			localStorage.setItem(key, JSON.stringify(this.choice));
		} catch {
			// It counts until the page is closed.
		}
	}

	get bits(): number {
		const c = this.choice;
		return c.protocol === 'uart' ? frames[c.uart.frame]!.bits : c.protocol === 'spi' ? c.spi.bits : 8;
	}

	/** What to ask the server for; undefined without a protocol. */
	get request(): Omit<MessageInitShape<typeof GetLogicDecodingRequestSchema>, 'capture' | '$typeName'> | undefined {
		const c = this.choice;
		const there = (ch: number) => (ch < 0 ? undefined : ch);
		const glitchNs = c.glitch;
		switch (c.protocol) {
			case 'uart': {
				const { channel, baud, invert, frame } = c.uart;
				return { glitchNs, protocol: { case: 'uart', value: { channel, baud, invert, ...frames[frame]! } } };
			}
			case 'i2c':
				return { glitchNs, protocol: { case: 'i2c', value: { ...c.i2c } } };
			case 'spi': {
				const s = { ...c.spi };
				return { glitchNs, protocol: { case: 'spi', value: { ...s, out: there(s.out), in: there(s.in), select: there(s.select) } } };
			}
		}
	}

	/** The lines it reads, in the order of their colours. */
	get lines(): { channel: number; name: string }[] {
		const c = this.choice;
		const list =
			c.protocol === 'uart'
				? [{ channel: c.uart.channel, name: 'Data' }]
				: c.protocol === 'i2c'
					? [
							{ channel: c.i2c.clock, name: 'SCL' },
							{ channel: c.i2c.data, name: 'SDA' }
						]
					: c.protocol === 'spi'
						? [
								{ channel: c.spi.clock, name: 'CLK' },
								{ channel: c.spi.out, name: 'MOSI' },
								{ channel: c.spi.in, name: 'MISO' },
								{ channel: c.spi.select, name: 'CS' }
							]
						: [];
		return list;
	}

	lanes(settings: LogicSettings): Lane[] {
		const lanes: Lane[] = [];
		for (let channel = 0; channel < 16; channel++) {
			if (!((settings.channels >> channel) & 1)) continue;
			const i = this.lines.findIndex((l) => l.channel === channel);
			lanes.push({ channel, name: this.lines[i]?.name ?? '', colour: colours.used[i] ?? colours.wave });
		}
		return lanes;
	}
}

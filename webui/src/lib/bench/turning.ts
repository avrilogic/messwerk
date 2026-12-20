// What a Turn control turns: a value out of a list, or a number. Pure.

export interface Turning {
	/** What is turned, for the line below the value. */
	name: string;
	text: string;
	/** Where the wheel stands. */
	at: number;
	/** Whether there is something below and above. */
	less: boolean;
	more: boolean;
	/** Goes so many steps, below zero backwards. */
	step: (by: number) => void;
	/** The list to choose from directly. */
	list?: { texts: string[]; chosen: number; choose: (i: number) => void };
	/** The number to write directly. */
	number?: { value: string; write: (text: string) => void };
}

const clamp = (v: number, min: number, max: number) => Math.min(max, Math.max(min, v));

export function ofList<T>(name: string, values: T[], value: T, text: (v: T) => string, set: (v: T) => void): Turning {
	const i = values.indexOf(value);
	const go = (to: number) => {
		const next = clamp(to, 0, values.length - 1);
		if (next !== i && values.length) set(values[next]!);
	};
	return {
		name,
		text: text(value),
		at: i,
		less: i > 0,
		more: i < values.length - 1,
		step: (by) => go(i + by),
		list: { texts: values.map(text), chosen: i, choose: go }
	};
}

export function ofNumber(
	name: string,
	range: { value: number; min: number; max: number; step: number },
	text: (v: number) => string,
	set: (v: number) => void
): Turning {
	const { value, min, max, step } = range;
	const go = (to: number) => {
		// Steps lie on round numbers; a written value may lie between them.
		const next = Number(clamp(to, min, max).toPrecision(9));
		if (next !== value) set(next);
	};
	return {
		name,
		text: text(value),
		at: value / step,
		less: value > min,
		more: value < max,
		step: (by) => go((by > 0 ? Math.floor(value / step + 1e-6) + by : Math.ceil(value / step - 1e-6) + by) * step),
		number: {
			value: String(value),
			write: (t) => {
				const n = Number(t.trim().replace(',', '.'));
				if (t.trim() && Number.isFinite(n)) go(n);
			}
		}
	};
}

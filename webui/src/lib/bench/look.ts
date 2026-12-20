// Classes that several kinds of keys share.

const key =
	'relative flex min-w-0 select-none items-center justify-center gap-0.5 rounded-sm border border-edge border-t-key-light bg-key px-1.5 ' +
	'outline-none hover:bg-accent active:brightness-125 disabled:pointer-events-none disabled:opacity-45 ' +
	'focus-visible:ring-2 focus-visible:ring-ring aria-pressed:border-t-edge aria-pressed:bg-primary aria-pressed:text-primary-foreground';

/** How a key looks: in the bottom row, or among the settings. */
export const keyLook = (wide: boolean) =>
	wide
		? `${key} h-13 flex-1 basis-0 flex-col px-1 flat:h-11 flat:px-0.5`
		: `${key} h-13 flex-col wide:h-11 wide:flex-row wide:has-[span+span]:justify-between wide:gap-3 wide:px-3 flat:h-10 flat:px-2`;

// The only place that sets up Superforms. This app is a pure SPA and its server
// speaks Connect, so there are no form actions: the schema is checked in the
// browser, then `submit` makes the call (docu/architecture.md, "Forms").
import { toast } from 'svelte-sonner';
import { superForm } from 'sveltekit-superforms';
import { valibotClient } from 'sveltekit-superforms/adapters/valibot';
import type { GenericSchema } from 'valibot';
import { errorText } from './api.js';

type Values = Record<string, unknown>;

interface Options {
	/** Empty the form again after a success. */
	reset?: boolean;
	/** What to do with the backend's refusal; a toast otherwise. */
	failed?: (message: string) => void;
}

/**
 * A form: `$form` holds the values, `$errors` what the schema says about them,
 * `$submitting` is true during the call. Put `use:enhance`, `method="POST"` and
 * `novalidate` on the <form>, the fields into <FormField>.
 *
 * `submit` gets the checked values. If it throws, the form keeps what was typed
 * and still counts as changed.
 */
export function createForm<T extends Values>(
	schema: GenericSchema<T, T>,
	initial: T,
	submit: (values: T) => Promise<unknown>,
	{ reset = false, failed = toast.error }: Options = {}
) {
	return superForm<T, never>(initial, {
		SPA: true,
		// One sentence per field: the first that is wrong.
		validators: valibotClient(schema, { config: { abortPipeEarly: true } }),
		resetForm: reset,
		clearOnSubmit: 'errors-and-message',
		// There are no load functions to run again and no action whose result a page shows.
		invalidateAll: false,
		applyAction: false,
		async onUpdate({ form, cancel }) {
			if (!form.valid) return;
			try {
				await submit(form.data);
			} catch (err) {
				cancel();
				failed(errorText(err));
			}
		}
	});
}

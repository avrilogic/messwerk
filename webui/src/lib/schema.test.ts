import { safeParse, type GenericSchema } from 'valibot';
import { expect, it } from 'vitest';
import { newPassword, unlock } from './access/schema.js';
import { text } from './schema.js';

const says = (schema: GenericSchema, input: unknown) => safeParse(schema, input).issues?.map((i) => i.message) ?? [];

it('a name loses the spaces around it and must not be empty', () => {
	expect(safeParse(text('The name', 5), ' tape ').output).toBe('tape');
	expect(says(text('The name', 5), '  ')).toEqual(['The name is missing.']);
	expect(says(text('The name', 5), 'too long')).toEqual(['The name must have at most 5 characters.']);
});

it('only a new password has a shortest length', () => {
	expect(says(unlock, { password: 'x' })).toEqual([]);
	expect(says(unlock, { password: '' })).toEqual(['The password is missing.']);
	expect(says(newPassword, { password: 'x' })).toEqual(['The password must have at least 8 characters.']);
});

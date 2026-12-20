import * as v from 'valibot';

export const unlock = v.object({ password: v.pipe(v.string(), v.nonEmpty('The password is missing.')) });

export const newPassword = v.object({
	password: v.pipe(
		v.string(),
		v.minLength(8, 'The password must have at least 8 characters.'),
		v.maxLength(200, 'The password must have at most 200 characters.')
	)
});

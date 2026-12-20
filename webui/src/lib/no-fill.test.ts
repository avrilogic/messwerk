import { readdirSync, readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { Input } from './components/ui/input/index.js';
import { noFill } from './no-fill.js';

describe('noFill', () => {
	it('keeps password managers out of ordinary fields', () => {
		expect(noFill()).toEqual({
			autocomplete: 'off',
			'data-1p-ignore': true,
			'data-lpignore': 'true',
			'data-bwignore': true,
			'data-form-type': 'other'
		});
		expect(noFill({ type: 'password' }).autocomplete).toBe('new-password');
	});

	it('leaves login fields fillable', () => {
		expect(noFill({ autocomplete: 'username' })).toEqual({ autocomplete: 'username' });
		expect(noFill({ type: 'password', autocomplete: 'current-password' })).toEqual({
			autocomplete: 'current-password'
		});
	});
});

describe('Input', () => {
	it('sets the attributes by itself', () => {
		const html = render(Input, { props: { type: 'password' } }).body;
		expect(html).toContain('autocomplete="new-password"');
		expect(html).toContain('data-bwignore');
	});
	it('stays out of the way of a login', () => {
		const html = render(Input, { props: { type: 'password', autocomplete: 'current-password' } }).body;
		expect(html).toContain('autocomplete="current-password"');
		expect(html).not.toContain('data-bwignore');
	});
});

describe('raw fields', () => {
	it('every <input> and <textarea> spreads noFill()', () => {
		const files = readdirSync('src', { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.svelte'));
		expect(files.length).toBeGreaterThan(10);
		const offenders = files.flatMap((file) => {
			const tags = readFileSync(`src/${file}`, 'utf8').match(/<(input|textarea)\b[^>]*>/g) ?? [];
			return tags
				.filter((tag) => !/type="(checkbox|radio|file|hidden)"/.test(tag))
				.filter((tag) => !tag.includes('noFill(') && !tag.includes('{...fill}'))
				.map((tag) => `${file}: ${tag.slice(0, 60)}`);
		});
		expect(offenders).toEqual([]);
	});
	it('no list is the browser\'s own: bench/Pick, bench/Turn or ui/select', () => {
		const files = readdirSync('src', { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.svelte'));
		expect(files.filter((f) => /<(select|datalist)\b/.test(readFileSync(`src/${f}`, 'utf8')))).toEqual([]);
	});
});

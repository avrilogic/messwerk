import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';

// The backend listens on 8830; the dev server forwards the API to it.
const backend = process.env.MESSWERK_BACKEND ?? 'http://localhost:8830';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			preprocess: vitePreprocess(),
			// A pure SPA: the backend serves build/ and falls back to index.html.
			adapter: adapter({ pages: 'build', assets: 'build', fallback: 'index.html', strict: true })
		})
	],
	server: {
		proxy: {
			'/messwerk.v1.': { target: backend, changeOrigin: false },
			'/media/': { target: backend, changeOrigin: false }
		}
	},
	test: {
		projects: [
			{ extends: true, test: { name: 'unit', include: ['src/**/*.test.ts'] } },
			{
				// The contract against a running backend (tests/api/setup.ts starts it).
				extends: true,
				test: {
					name: 'api',
					include: ['tests/api/**/*.test.ts'],
					globalSetup: ['tests/api/setup.ts'],
					testTimeout: 20_000,
					// There is one bench for all of them.
					fileParallelism: false
				}
			}
		]
	}
});

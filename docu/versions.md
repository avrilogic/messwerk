# Versions

Rule: every dependency is on its newest major version. This page lists the
exceptions and choices that look odd, with the reason. Last checked on
2026-12-20 with `node scripts/deps.mjs outdated` and `audit`.

## Not the newest

| What | Here | Newest | Why | Until |
|---|---|---|---|---|
| TypeScript | 6 | 7.0 | SvelteKit 3.5.2 declares `typescript: ^6.0.0 \|\| ^7.1.0`; 7.0 is left out (`npm view @sveltejs/kit peerDependencies`) | TypeScript 7.1 |

## Looks odd

| What | Why |
|---|---|
| `overrides.runed` in `webui/package.json` | `bits-ui` 2.24 brings `runed` 0.35, whose optional peer is SvelteKit 2. npm would install SvelteKit 2 next to 3, with its known vulnerabilities. The override gives it ours |
| `connectrpc.com/connect/v2` | Version 2 (October 2026) has its own module path. `go list -m -u` never mentions it for someone on version 1; `scripts/deps.mjs outdated` asks for it |
| `uuid` without a package | Part of Go's standard library since 1.27 |

## Libraries we chose

| For | Choice | Why |
|---|---|---|
| Forms | `sveltekit-superforms` 3 | Errors at the fields, focus on the first wrong one, "changed", double submits: each page had its own part of that |
| Schemas | `valibot` 1, not `zod` 4 | Size in the browser, see below. Both have an adapter in Superforms, and runed takes both |
| State in the address | `runed`, `useSearchParams` | Reads and writes it through a schema. No page needs it at the moment. Further helpers (`Debounced`, `PersistedState`, `resource`) are there when a page needs them |

What a schema library adds to a page with one form of five fields, measured on
2026-12-20 with Superforms 3.1.0 (Vite, minified, gzip; Superforms alone is
16.6 kB):

| | gzip |
|---|---|
| Valibot 1.6.0 | 2.4 kB |
| Zod 4.6.7, `zod/mini` | 6.8 kB |
| Zod 4.6.7 | 25.9 kB |

Use the client adapter (`valibotClient`) with explicit first values, as
`src/lib/form.ts` does. The full adapter derives them through a JSON schema and
costs another 6.4 kB.

Superforms lists all the schema libraries it supports as optional dependencies,
so npm installs `zod`, `joi`, `effect` and others too. They only lie in
`node_modules`; nothing of them reaches the browser, but `npm audit` sees them.

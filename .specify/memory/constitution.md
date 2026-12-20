# messwerk Constitution

messwerk shows and operates the measuring instruments of one bench in the
browser. What it shows is what the instrument measured: no reading is
smoothed, invented or carried over from a setting that no longer holds. What
the instrument cannot say is missing on the page, too.

## Core Principles

### I. Keep it simple

One binary, one folder with files, one static SvelteKit app served by that
binary. No database, no message broker, no second service. The only other
program is ffmpeg, which encodes videos. A dependency comes in only when it saves clearly more than it costs, and the
plan names why. When two designs both work, the one with less code wins, even
if it is less general. What is "nice for later" goes to a *Later* list in the
spec, not into the code.

### II. A core that knows no technology

The backend is cut by business module (`meter`, `scope`, `logic`, `video`, `access`), not by
layer. Each module has a core: its rules, its use cases and its ports. Files, HTTP,
devices and protobuf are adapters around it. `docu/architecture.md` shows the parts.

1. **A change of state is decided by a method of the aggregate.** A store
   keeps the result and nothing more; no rule in a handler.
2. **The core uses the standard library and the kernel only.** The
   architecture test checks it. If it fails, the code is in the wrong place.
   Widening its lists is an amendment of this document, never a fix on the
   way.
3. **A port exists only for what leaves the process or is not predictable**:
   files, instrument, network, clock, ids, randomness. It belongs to the module that
   uses it and is named after what that module needs, not after a table or a
   product.
4. **One port method happens as a whole or not at all**, also when the
   machine stops in between. What must survive a crash between two of them
   gets a state of its own (a recording that was `running` becomes
   `interrupted`).
5. **Nothing belongs to a person.** The instruments and everything recorded
   with them belong to the bench. Who may operate it may do so with all of
   it.
6. **Protobuf types stay in `rpc`**, and one function turns errors into
   Connect codes.
7. **The core reads no clock and makes no ids.** They come in as values, so
   every rule can be tested with fixed ones.
8. **A module without a rule of its own gets no aggregate.** Use case and
   store are enough (`access`).

Deliberately absent: event buses, CQRS, unit-of-work objects, a repository
per table, DTOs per layer, dependency-injection containers.

Things are saved with the version they were read with. If somebody was
faster, the call fails with `aborted` and changes nothing.

### III. The contract lives in `proto/`

The Connect services under `proto/messwerk/v1/` are the only interface of the
backend. Code for the backend and the web app is generated (`npm run gen`),
checked in and never edited by hand. A change starts in the proto and stays
backward compatible within `v1`. Plain HTTP exists for the probes, the web
app and for what a browser can only fetch by address (`/media/`: live pictures,
sound, files); it only reads. Agents use the same services over MCP (`/mcp`).

### IV. Nothing is trusted

- Watching is open to everybody on the network. Once a password is set, every
  other call needs it. Only calls whose name starts with `Get`, `List` or
  `Watch` are open, so a new one is closed until its name promises that it
  changes nothing. A tool for agents says the same at its registration.
- The backend checks everything again; the web app only decides what to show.
- Outgoing calls go to addresses the operator allowed, follow no redirects and
  have a time limit.
- What an instrument sends is checked like any other input: a packet that does
  not add up is dropped, never guessed at.
- Nothing is ever written to an instrument's permanent memory.
- Password managers stay out of every field: the components in
  `webui/src/lib/components/ui` set the attributes of `webui/src/lib/no-fill.ts`,
  raw fields spread `noFill()`, and a test looks for those that do not. The
  only exceptions are sign-in fields (`autocomplete="username"` or
  `"current-password"`).
- No secret is in the repo, and no log, answer or error text shows one. The
  password is stored as a hash only.

### V. Tested against the real thing

- Rules: plain tests of the aggregate, every action in every state.
- Stores and adapters: against a real folder, a real ffmpeg and a real HTTP
  server on localhost. No mocks.
- Instruments: the driver against a simulated device that also misbehaves as
  the real one does, and once by hand against the real one before a release.
- User stories: through the contract, as a browser would, in
  `webui/tests/api`. Every acceptance scenario has one.

### VI. Current dependencies

Before a dependency is added, its newest major version is looked up, not
remembered (`npm view <pkg> dist-tags`, `node scripts/deps.mjs outdated`).
Where the newest does not fit, `docu/versions.md` says why, with evidence.
SvelteKit is 3 or newer, never 2. A known vulnerability is fixed before other
work (`docu/updates.md`).

## Technical Guardrails

- Go 1.27 without cgo, `connectrpc.com/connect/v2`. Module in `backend/`.
- Data is JSON and CSV in one folder, written through `platform/files`, so
  that a file is always whole.
- SvelteKit 3 as a static SPA (`adapter-static`, `ssr = false`), Svelte 5
  runes, Tailwind CSS 4, shadcn-svelte, Connect-Web. App in `webui/`.
- Times are stored in UTC (RFC 3339) and shown in the browser's zone.
- UI text, identifiers, comments, commit messages and documentation in
  English. Mermaid where a diagram makes something clearer.
- An error says what is wrong and what to do; a refused limit names the limit.

## Development Workflow

- Features are specified with Spec Kit under `specs/NNN-name/`
  (`spec.md` → `plan.md` → `tasks.md`). An open `[NEEDS CLARIFICATION]` blocks
  the next document.
- A task is done when the checks in `CLAUDE.md` pass.
- Files written by an older version stay readable. A field that is missing has
  a sensible default.
- Commit and push only when the maintainer asks.

## Governance

This constitution takes precedence over plans and tasks. A plan that deviates
says why under *Complexity Tracking*. Amendments change the version (MAJOR: a
principle removed or redefined; MINOR: one added; PATCH: wording) and the
date below.

**Version**: 2.1.0 | **Ratified**: 2026-12-19 | **Last Amended**: 2026-12-20

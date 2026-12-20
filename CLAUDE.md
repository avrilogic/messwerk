# messwerk — notes for agents

What it is: README.md. Principles: `.specify/memory/constitution.md`; read it
before changing behaviour, above all principle II (the core knows no
technology). How the parts fit: `docu/architecture.md`.

Branch `master`. There is no container image: the program runs as a service next
to the devices (`docu/installation.md`).

## Rules

- Documentation, UI text and comments in English; Mermaid where a diagram
  helps.
- Commit and push only when the maintainer says so. CI secrets, releases and
  deployments need their word each.
- Features go through Spec Kit: `/speckit-specify`, `/speckit-plan`,
  `/speckit-tasks`, `/speckit-implement`.
- No secrets in the repo.
- Every input field gets the no-fill attributes (`webui/src/lib/no-fill.ts`).
- A list to choose from is always the select of shadcn-svelte, never the
  browser's `<select>`: `bench/Pick` and `bench/Turn` at the instruments,
  `components/ui/select` elsewhere.
- Forms: `createForm` (`webui/src/lib/form.ts`), `FormField` and a Valibot schema
  in `<module>/schema.ts`; state in the address: `useSearchParams` of runed
  (`docu/architecture.md`).
- The look is messwerk's own (`docu/architecture.md`, *The web app*): phone
  first, the parts in `webui/src/lib/bench`, colours only from `look.css`.
  The components of shadcn-svelte are for dialogs, menus and fields.
- SvelteKit 3 or newer, never 2. Look up the newest major version before
  adding a dependency; exceptions go into `docu/versions.md`.
- If the architecture test fails, move the code. Do not widen the test.
- A rule belongs into the aggregate, not into a handler and not into a store.
  A port method is named after what the module needs, not one per screen.
- A call that only reads is named `Get…`, `List…` or `Watch…`: those are open
  to everybody, all others need the password once there is one. What an agent
  may do without it follows the same line (`docu/agents.md`).
- Generated code (`webui/src/lib/gen`, `backend/gen`) is never edited;
  `npm run gen` writes it.
- After `npx shadcn-svelte add`, compare `git diff webui/package.json`: the
  tool writes older versions.
- What is known about the devices and their protocols: `docu/instruments.md`.
  Never write to a device's EEPROM.
- Vulnerabilities and updates: skill `deps-update`, `docu/updates.md`.

## Checks before a commit

```sh
cd webui && npm run gen                       # changes nothing that is checked in
npm run check && npm test && npm run build
cd ../backend && gofmt -l . && go vet ./... && go test ./...
go build -o bin/messwerk ./cmd/messwerk
cd ../webui && MESSWERK_BIN=../backend/bin/messwerk npm run test:api
node scripts/deps.mjs audit                   # from the root
```

They need `ffmpeg` 7.1 or newer, on the path or in `MESSWERK_FFMPEG`; without it
the tests that write videos are skipped or fail. On Windows also
`GOOS=linux go vet ./...`: the USB and video code is only compiled for Linux.

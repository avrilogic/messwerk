# Development

Needs Node from 24 on and ffmpeg 7.1 or newer, on the path or named by
`MESSWERK_FFMPEG`. Go: `go.mod` names the version; an older installed Go fetches it
by itself (`GOTOOLCHAIN=auto`, the default).

## Run it

```sh
cd webui && npm ci && npm run dev                # web app on :5173, forwards the API to :8830
cd backend && MESSWERK_DEMO=true go run ./cmd/messwerk serve     # in a second terminal
```

`MESSWERK_DEMO=true` simulates every device. Data goes into `backend/data`, which git
ignores; `MESSWERK_DATA` puts it elsewhere.

| Simulated | Shows |
|---|---|
| Multimeter | a value that wanders a little, for every function |
| Oscilloscope | 1 kHz between 0 and 2 V on channel 1, like the output for adjusting probes, and a 2 kHz sine on channel 2 |
| Logic analyzer | I²C on channels 0 and 1, a UART with 115200 baud on 2, SPI on 3 to 6, 1 kHz on 7; again every 20 ms |
| Video | a camera that moves, and a grabber with sound, a TV input and controls |

`deploy/build.sh` makes the whole thing in one binary for Linux: it builds the
web app and copies `webui/build/` into the folder the backend embeds,
`backend/internal/platform/webui/dist/`.

The drivers need Linux. Elsewhere they compile, but say that there is no USB.
[The instruments](instruments.md) describes the protocols.

## Tests

| What | Command | Needs |
|---|---|---|
| rules, stores, adapters, architecture | `go test ./...` in `backend/` | ffmpeg for the video writer |
| web app: view logic, schemas, colours, no-fill | `npm test` in `webui/` | nothing |
| user stories through the contract | `npm run test:api` in `webui/` | ffmpeg and `MESSWERK_BIN`, the built backend |

The API tests start the backend themselves with simulated devices, on a free port
and in a folder of its own:

```sh
cd webui
MESSWERK_BIN=../backend/bin/messwerk npm run test:api
```

On a Linux machine two kernel modules stand in for real video and sound hardware:
`modprobe vivid` makes TV inputs with every format and control, `modprobe
snd-aloop` a sound card that hears itself.

## Pictures of the pages

`node scripts/screenshots.mjs` takes those in `docu/images` from the simulated
instruments. Both servers have to run as above, and it needs Chrome or Edge. Take them
again when the look changes.

## Generated code

`npm run gen` in `webui/` writes it from `proto/` (`scripts/gen.mjs`); buf comes
with the web app's packages. Check in what it changes; CI compares.

## shadcn-svelte components

`npx shadcn-svelte add <name>` in `webui/`. They are for dialogs, menus and fields;
the instruments are made of the parts in `src/lib/bench`
([the look](architecture.md#the-look)). Afterwards compare `git diff package.json`:
the tool writes the versions it knows and has put `tailwind-variants` back to 3
before. A component with a field of its own needs the no-fill attributes; the test
says so.

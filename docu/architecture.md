# Architecture

One binary serves the API, the web app and the agents, talks to the devices
and keeps everything in one folder. The rules behind this page are principle II of
the constitution (`.specify/memory/constitution.md`).

```mermaid
flowchart LR
    B[Browser<br/>webui/]
    A[Agent]
    subgraph service[messwerk, one process]
        RPC[rpc<br/>protobuf ↔ core]
        WEB[web<br/>pictures, sound, files]
        MCP[mcp<br/>tools ↔ core]
        subgraph core[Core: no files, no HTTP, no USB, no protobuf]
            SVC[Services<br/>meter, scope, logic, video]
            RULES[Rules<br/>recordings, trigger, decoders,<br/>still picture]
            PORTS{{Ports<br/>Device, Store, Recorder}}
        end
        FILE[file<br/>JSON, CSV]
        DRV[hantek365, hantek6022,<br/>fx2lafw, v4l2, or demo]
        FF[ffmpeg]
    end
    DATA[(one folder)]
    D[Devices]

    B -- Connect --> RPC --> SVC --> RULES
    B -- GET /media/ --> WEB --> SVC
    A -- MCP --> MCP --> SVC
    SVC --> PORTS
    FILE -. implements .-> PORTS
    DRV -. implements .-> PORTS
    FF -. implements .-> PORTS
    FILE --> DATA
    FF --> DATA
    DRV --> D
```

Arrows of use point inwards: adapters know the core, the core knows nobody.
The wiring is in one place and is the only code that knows everything.

## Where things are (Go)

| Package in `backend/` | Does |
|---|---|
| `cmd/messwerk` | `serve`, `remove-password`, `healthcheck` |
| `internal/server` | the wiring: adapters into services, services into the mux, security headers, cross-origin check; starts and ends the devices |
| `internal/kernel` | errors with a kind |
| `internal/access` | the optional password, its sessions, the throttle. `rpc` also holds the interceptor that lets only reading calls through without it |
| `internal/meter` | the multimeter: `reading.go`, `interval.go`, `recording.go` (aggregate), `service.go` (live view, history, use cases) |
| `internal/scope` | the oscilloscope: `settings.go`, `plan.go` (how to sample), `signal.go` (trigger, measurements), `frame.go` (the picture), `auto.go` |
| `internal/logic` | the logic analyzer: `settings.go`, `taker.go` (trigger), `capture.go` (waves, activity), `uart.go`, `i2c.go`, `spi.go`, `vcd.go` |
| `internal/video` | pictures: `device.go`, `camera.go` (one device and its loop), `still.go` (does it move), `rule.go` (when to stop), `recording.go` (aggregate) |
| `internal/bench` | sums up the others in a few words for the bar at the bottom of the pages |
| `…/hantek365`, `…/hantek6022`, `…/fx2lafw`, `…/v4l2` | the drivers ([the instruments](instruments.md)) |
| `…/demo` | simulated devices for development and the API tests |
| `…/file`, `…/ffmpeg`, `…/rpc`, `…/web`, `…/mcp` | the other adapters |
| `internal/platform` | serves every module and knows none: `config`, `files` (files that are always whole), `fx2` (firmware into an FX2 chip), `usbfs` (USB without libusb), `rpcx` (errors, streams), `mcpx` (tools), `password`, `webui` |
| `internal/arch_test.go` | the dependency rule as a test |
| `gen` | generated from `proto/` |

An aggregate keeps its fields closed. `Data()` hands out a copy, `Restore` is for
stores. So a state can only change through a method.

The architecture test reads the source files itself instead of running
`go list`. `go test` caches results and knows only the files a test opens
itself; with `go list` it kept answering "ok" after a forbidden import had
been added.

## From the device to the page

Each service has one loop per device that owns it. The loop waits while the
device is away and goes on when it is back.

```mermaid
sequenceDiagram
    participant D as Device
    participant S as Service
    participant P as Every open page
    loop as long as it is connected
        S->>D: next reading, capture or picture
        D-->>S: packet, samples
        S->>S: check, trigger, measure
        S-)P: something is new
        P->>S: what is the newest?
    end
```

- Pages follow a stream (`Watch…`). It carries the newest state, not a queue: a
  slow page skips pictures and never lags behind.
- A stream ends after ten minutes and the page opens the next one
  (`src/lib/follow.ts`). Every five seconds at the latest something comes; a page
  that hears nothing for 15 seconds connects again.
- A browser keeps at most six connections to an address without HTTP/2. So the bar
  at the bottom has one stream for all instruments (`WatchBench`), and a page has
  one for its own.
- **The oscilloscope samples only while somebody watches**, and a camera is open
  only while somebody watches or it records. The multimeter is always read.
- **Operating** goes through the same loop, between two captures, so nothing
  ever talks to a device from two sides.
- The picture of the oscilloscope has at most 1,200 points per channel, each with
  the lowest and highest of its samples; so a spike of one sample stays visible.
  The waves of the logic analyzer work the same way: a strip says whether a
  channel was low, high or both in it.

## Video

```mermaid
flowchart LR
    V[v4l2<br/>/dev/videoN] -- pictures --> C[camera loop]
    S[sound card] -- ffmpeg --> C
    C -- JPEG after JPEG --> L[live picture]
    C -- 32 × 24 fields --> M[does it move?]
    C -- Matroska, with the time of each piece --> F[ffmpeg] --> MP4[(videos/*.mp4)]
    M -- still for long enough --> C
```

messwerk reads the device itself. Live picture, the watch over still pictures and
the recording are three readers of the same frames, so none disturbs another.
ffmpeg only encodes; it gets picture and sound in one stream with the time each
piece was taken, so they stay together for hours although the clocks of grabber
and computer differ. The file can be played up to the last seconds even if the
machine is switched off while it records.

## A recording's life

```mermaid
stateDiagram-v2
    [*] --> running: start
    running --> finished: stop, by a person or by a rule
    running --> interrupted: the service ended in between
    finished --> [*]
    interrupted --> [*]
```

If the service ends, the next start marks what was still `running` as
`interrupted`. While the multimeter records, the app does not switch the kind of
measurement. If somebody does it at the device, those readings are left out: a gap,
not volts among ohms.

## What is kept

```
access.json                 password (argon2id) and sessions (SHA-256)
meter.json                  interval of the multimeter
scope.json                  zero of the oscilloscope's inputs
video.json                  settings of every video device, by its USB identity
recordings/<id>.json|.csv   recording of the multimeter: what it is, and its points
videos/<id>.json|.mp4       the same for videos
```

A JSON file is written beside its place and then renamed, so it is always whole.
Points are appended line by line. Settings of the oscilloscope and the last capture
of the logic analyzer live in memory only.

## A call from outside to inside

1. **HTTP:** a request from a page of another site is refused
   (`Sec-Fetch-Site`, `Origin`); calls over 1 MiB too.
2. **Interceptor:** `Get…`, `List…`, `Watch…` pass. If there is a password, every
   other call needs a session.
3. **rpc:** protobuf into plain values. Decides nothing.
4. **Service:** loads, compares the version, lets the aggregate decide, saves.
5. **rpcx:** turns a refusal into a Connect code with its text. Any other
   error is logged, and the caller reads "internal error".

| Kind of refusal | Connect code |
|---|---|
| invalid | `invalid_argument` |
| not found | `not_found` |
| the password is missing or wrong | `unauthenticated` |
| wrong state, or the device is away | `failed_precondition` |
| changed in the meantime | `aborted` |
| limit reached | `resource_exhausted` |

The agents' tools take the same way from step 4 on ([agents.md](agents.md)).

## The web app

No layers. `src/lib/api.ts` is the only place that makes clients;
`src/lib/<module>/` holds what its pages share, with pure functions and their
tests; `src/routes/` holds the pages. The app decides nothing the backend
does not check again. `src/lib/gen` and `src/lib/components/ui` are not
written by hand, except for the no-fill attributes of the fields.

### The look

messwerk looks like the front of an instrument, and a phone is its first size, not
its smallest. Every instrument has the same parts (`src/lib/bench`):

```mermaid
flowchart TB
    subgraph phone[Phone: one below the other]
        direction TB
        s1[Strip: name, state] --> s2[Screen] --> s3[Values] --> s4[Boxes: what can be set] --> s5[Keys for the chosen box] --> s6[Run and the like] --> s7[Nav: all instruments]
    end
```

- **Box:** a value that can be chosen. Its keys then appear, so there is no page
  full of controls.
- **Turn:** the control for what has many steps: press and hold − and +, pull the
  wheel, or tap the value to choose or write it.
- **Key** shows the value it changes; **Pick** is a key that opens a list. That list is
  always the select of shadcn-svelte, with lines high enough for a finger, and never the
  browser's own, which looks different on every device. A test watches over it.
- From 64 rem of width, and on a phone held across, the keys stand at the right of
  the screen (the variants `wide` and `flat` in `app.css`).
- **Nav** says what each instrument does right now, so a running recording is seen
  from everywhere.

There is one look, dark in daylight too. `src/look.css` holds all colours; yellow
and blue are channels 1 and 2, orange is the trigger, green goes, red stops, and they
mean nothing else. A test demands a contrast of 4.5 for every text. Corners are
square, the font is IBM Plex Sans Condensed, which gives numbers much room on a phone.

### Forms

Superforms handles the forms, Valibot the rules of their fields
([why these](versions.md#libraries-we-chose)). The app is a pure SPA and the
server speaks Connect, so there are no form actions: the schema is checked in
the browser, then the call goes out.

- `src/lib/form.ts` is the only place that sets up Superforms: `createForm(schema,
  initial, submit)`. Put `method="POST" novalidate use:enhance` on the form.
- `src/lib/components/FormField.svelte` ties label, field and error together.
- `src/lib/<module>/schema.ts` holds the schemas, `src/lib/schema.ts` the fields
  they share. A schema only says earlier what the backend would refuse anyway.
  `tests/api/forms.test.ts` sends the limits to both and fails if they differ.

### State in the address

What a link should keep belongs in the address, such as the video device. For
filters and the like: `useSearchParams` of runed with a Valibot schema. Call it
once per page and hand the result down, and read the value from it, not from
`page.url`.

## A new instrument

1. Contract in `proto/messwerk/v1/<module>.proto`, then `npm run gen`.
2. Core: rules with their tests first, then ports, then use cases.
3. The driver with a test against a simulated device that misbehaves as the real one
   does, and a `demo`.
4. `rpc` and `mcp`, then the wiring and a line in `internal/server/glance.go`.
5. API tests in `webui/tests/api`, then the page from the parts in
   `src/lib/bench`, and its place in `Nav`.
6. What was learned about the device: [instruments.md](instruments.md), and its USB
   id in `deploy/60-messwerk.rules`.

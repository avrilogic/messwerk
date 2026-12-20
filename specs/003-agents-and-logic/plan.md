# Plan 003

## Agents

MCP over HTTP at `/mcp`, in the same process. Every module gets one more adapter, `mcp`,
beside `rpc`; both call the same services, so a rule holds for a person and an agent
alike.

- **Few tools with many answers.** An agent pays for every call with time and for every
  line with attention. `scope_set` takes all settings at once and `logic_capture` sums up
  what happened instead of returning a million samples.
- **Reading or operating is part of a tool's registration** (`mcpx.Read`,
  `mcpx.Operate`), as the name is for a Connect call. Operating needs the header
  `Authorization: Bearer <password>` if there is a password.
- **Stateless.** No session to lose at a restart.

The alternative, a program of its own that calls the Connect API, would have to be
installed wherever an agent runs.

## Logic analyzer

Module `logic`. The driver `fx2lafw` speaks to the firmware of sigrok; loading it is the
same as for the oscilloscope and moved to `platform/fx2`.

- **Trigger in software** while the stream comes in, with a ring for the part before it.
- **The decoders are in the core**, plain functions over the samples. They give messages
  of words with their place, so the page draws them and an agent reads them from the same
  result.
- **The page gets waves, not samples**: per channel and strip "low, high or both", for the
  part it shows. Zooming asks again.

## The page

- `src/lib/bench` holds the parts (strip, screen, box, key, turn, nav), each page puts
  them together. `docu/architecture.md`, *The look*, describes them.
- One look. The themes of the template are gone, and with them the choice between light
  and dark: an instrument has one face, and its colours have meanings.
- **One stream for the bar.** A browser opens six connections to an address, and a bar that
  followed four instruments would use most of them. `BenchService.WatchBench` sums up.
- Three drafts were drawn, for phone and computer: A with softkeys whose meaning changes
  with the chosen box, B as a light front panel with knobs, C with every instrument on the
  screen at once. A was chosen.

## Dependencies

New: `github.com/modelcontextprotocol/go-sdk`, the official one; the protocol has enough
corners (versions, streams, schemas). `@fontsource/ibm-plex-sans-condensed`. Gone:
`mode-watcher`, `@fontsource-variable/inter`.

## Complexity Tracking

| Deviation | Why |
|---|---|
| `/mcp` is a second interface beside the contract | agents speak MCP and nothing else; it is an adapter without rules |
| The password in the header of an agent | a session needs a page to sign in on; the agent's settings are the only place |

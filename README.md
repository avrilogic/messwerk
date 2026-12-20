# messwerk

The measuring instruments of one bench in the browser: an oscilloscope, a
logic analyzer, a multimeter, and everything that delivers a picture over
USB. Shown, operated and recorded from any phone or computer on the network,
and by agents.

- **Scope** (Hantek DSO-6022BL): two channels, trigger on either edge,
  run/stop/single, automatic setup, rolling display for slow signals,
  measurements, every sample as CSV.
- **Logic analyzer** (the same box with its button at *P*, or a plain FX2
  board): 16 channels, up to 24 MS/s, trigger, and decoders for UART, I²C and
  SPI. Saves VCD for PulseView and GTKWave.
- **Multimeter** (Hantek 365): the reading in large, every function and range
  of the device, the curve of the last ten minutes, minimum/mean/maximum.
- **Video**: any camera, microscope or grabber that Linux knows, with the
  settings the device offers, and its sound. A recording can stop by itself when
  nothing moves any more, such as at the end of a tape.
- **Recordings** go on while the browser is closed.
- **Agents** use the same instruments over MCP, at `/mcp`.

No device has to be there. A page says what is missing and goes on by itself
when it is plugged in. Everybody on the network sees the same instruments and
may operate them; with a password set, the others may only watch.

| Part | What |
|---|---|
| `proto/` | the contract: Connect services, source of all generated code |
| `backend/` | Go service with the web app built in; talks to the devices itself |
| `webui/` | SvelteKit 3 app |
| `deploy/` | installation on a Debian or Ubuntu machine |
| `docu/` | [architecture](docu/architecture.md), [the instruments](docu/instruments.md), [agents](docu/agents.md), [development](docu/development.md), [configuration](docu/configuration.md), [installation](docu/installation.md), [updates](docu/updates.md), [versions](docu/versions.md) |
| `specs/` | features, written with Spec Kit |

## Try it

With simulated instruments, nothing to plug in:

```sh
cd webui && npm ci && npm run dev                     # the web app, on :5173
cd backend && MESSWERK_DEMO=true go run ./cmd/messwerk serve   # in a second terminal
```

More: [docu/development.md](docu/development.md). For the real thing:
[docu/installation.md](docu/installation.md).

Made from `jean/starter-template`.

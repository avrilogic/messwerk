# messwerk

The measuring instruments of one bench in the browser: an oscilloscope, a
logic analyzer, a multimeter, and everything that delivers a picture over
USB. Shown, operated and recorded from any phone or computer on the network,
and by agents.

![The oscilloscope with two channels](docu/images/scope-desktop.png)

| Scope | Logic analyzer | Multimeter | Video |
|---|---|---|---|
| ![Oscilloscope on a phone](docu/images/scope-phone.png) | ![Logic analyzer on a phone](docu/images/logic-phone.png) | ![Multimeter on a phone](docu/images/meter-phone.png) | ![Camera on a phone](docu/images/video-phone.png) |

The pictures show the simulated instruments that come with it.

- **Scope** (Hantek DSO-6022BL): two channels, trigger on either edge,
  run/stop/single, automatic setup, rolling display for slow signals,
  measurements, every sample as CSV.
- **Logic analyzer** (the same box with its button at *P*, or a plain FX2
  board): 16 channels, up to 24 MS/s, trigger, and decoders for UART, I²C and
  SPI. Saves VCD for PulseView and GTKWave.
- **Multimeter** (Hantek 365): the reading in large, every function and range
  of the device, minimum/mean/maximum, and a curve with an interval from every
  reading to one an hour.
- **Video**: any camera, microscope or grabber that Linux knows, with the
  settings the device offers, and its sound. A recording can stop by itself when
  nothing moves any more, such as at the end of a tape.
- **Recordings** go on while the browser is closed.
- **Agents** use the same instruments over MCP, at `/mcp`
  ([docu/agents.md](docu/agents.md)).

No device has to be there. A page says what is missing and goes on by itself
when it is plugged in. Everybody on the network sees the same instruments and
may operate them; with a password set, the others may only watch.

## Try it

With simulated instruments, nothing to plug in. Needs Node from 24 on, Go from
1.21 on (it fetches the version it needs) and ffmpeg 7.1 or newer:

```sh
cd webui && npm ci && npm run dev                     # the web app, on http://localhost:5173
cd backend && MESSWERK_DEMO=true go run ./cmd/messwerk serve   # in a second terminal
```

More: [docu/development.md](docu/development.md).

## Use it

On the Linux machine the devices are connected to, Debian 13 or Ubuntu 26.04 or
newer. One program and one folder with files; no database, no container:

```sh
deploy/build.sh
sudo sh deploy/install.sh       # then open http://<machine>:8830
```

Building on another computer, what the script changes, and a proxy in front:
[docu/installation.md](docu/installation.md).

**Two things to know first:**

- The ground of the DSO-6022BL is the ground of the computer. Clip it only to what
  is at earth potential, and never connect mains voltage.
- messwerk is made for a network you trust. It speaks plain HTTP, and without a
  password everybody who reaches it may operate it. Do not put it on the internet.

## What has been tried

| Device | State on 2026-12-20 |
|---|---|
| Hantek 365 | works |
| Hantek DSO-6022BL as an oscilloscope | streams at every rate; not compared with a known signal yet, nor plugged in again while messwerk runs |
| Logic analyzers | against the simulation only |
| Cameras | a microscope camera with an eMPIA chip works |
| Grabbers with a TV input | against the simulation only |

What is known about the devices and their protocols is in
[docu/instruments.md](docu/instruments.md). Reports about others are welcome, with
the output of `lsusb` and `journalctl -u messwerk`.

## What is where

| Part | What |
|---|---|
| `proto/` | the contract: Connect services, source of all generated code |
| `backend/` | Go service with the web app built in; talks to the devices itself |
| `webui/` | SvelteKit 3 app |
| `deploy/` | installation on a Debian or Ubuntu machine |
| `docu/` | [architecture](docu/architecture.md), [the instruments](docu/instruments.md), [agents](docu/agents.md), [development](docu/development.md), [configuration](docu/configuration.md), [installation](docu/installation.md), [updates](docu/updates.md), [versions](docu/versions.md) |
| `specs/` | features, written with [Spec Kit](https://github.com/github/spec-kit) |

`CLAUDE.md` lists the rules of the code and the checks before a commit, for people
and agents alike.

## Thanks

To the [sigrok](https://sigrok.org) project, whose free firmware `fx2lafw` messwerk
loads into the FX2 devices (from the distribution's package; it is not part of this
repository), to [mp035/hantek-365](https://github.com/mp035/hantek-365) for the
multimeter's protocol and to
[Ho-Ro/Hantek6022API](https://github.com/Ho-Ro/Hantek6022API) for what is known about
the oscilloscope. messwerk has nothing to do with Hantek.

## License

[AGPL-3.0](LICENSE)

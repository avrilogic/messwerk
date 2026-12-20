# Plan 001

Two modules beside `account`, cut like everything here: core, ports, adapters.

| | `meter` | `scope` |
|---|---|---|
| Core | `Reading`, aggregate `Recording`, live view with history | `Settings`, plan of a capture, trigger, traces, measurements, auto set |
| Port to the device | `Run`, `Select`, `Relative` | `Run`, `Capture`, `Roll` |
| Adapters | `hantek365`, `demo`, `pg`, `rpc` | `hantek6022`, `demo`, `pg`, `rpc` |

`internal/platform/usbfs` talks to USB devices through Linux' own interface
(`/dev/bus/usb`). It replaces libusb, so the program stays one static binary without cgo.
On other systems it reports that there is no USB; `MESSWERK_DEMO=true` serves simulated
devices for development and for the API tests.

## Decisions

- **Trigger and measurements on the server.** A capture is up to 100 KB, what the
  screen needs about 4 KB. The rules also get tested without a browser.
- **Streams, not polling.** `WatchMeter` and `WatchScope` send the newest state; a slow
  browser skips frames. A stream ends after ten minutes and the page opens the next one,
  so an ended session does not live on in it.
- **A capture is one large USB transfer.** It is queued on the Orange Pi and filled there
  at full speed. The network only carries it afterwards, so no samples are lost.
- **Firmware** for the oscilloscope: `sigrok-firmware-fx2lafw` from the distribution
  (GPL, in the device's RAM only). It is not part of this repo.
- **No container in production.** The service needs `/dev/bus/usb` of the machine and
  devices that come and go; a systemd unit (`deploy/`) is the shorter way.

## Complexity Tracking

| Deviation | Why |
|---|---|
| `TimePerDiv` etc. live in memory, not in the database | Settings of an instrument, not data. After a restart it starts with defaults, like the real thing |
| PostgreSQL 18 on `usb-vm` instead of 19 | what Ubuntu 26.04 ships; nothing here needs 19 |

# Configuration

Everything comes from the environment. A wrong value stops the start instead
of being ignored. What belongs to a device is set on its page and kept there.

| Variable | Default | Meaning |
|---|---|---|
| `MESSWERK_DATA` | `data` | the folder with everything that is kept: settings, password, recordings, videos |
| `MESSWERK_ADDR` | `:8830` | address and port to listen on |
| `MESSWERK_TRUST_PROXY` | `false` | believe the last `X-Forwarded-For` and `X-Forwarded-Proto`: the client's address, and that it uses HTTPS. Only if every client comes through a proxy that sets them: who reaches messwerk directly could otherwise claim any address and try passwords without end |
| `MESSWERK_DEMO` | `false` | simulate all devices instead of looking for them |
| `MESSWERK_FFMPEG` | `ffmpeg` | the program that writes videos and reads sound cards, 7.1 or newer |
| `MESSWERK_SCOPE_FIRMWARE` | `/usr/share/sigrok-firmware/fx2lafw-hantek-6022bl.fw` | firmware of the oscilloscope ([the instruments](instruments.md#firmware)) |
| `MESSWERK_LOGIC_FIRMWARE` | `/usr/share/sigrok-firmware/fx2lafw-sigrok-fx2-16ch.fw` | firmware of the logic analyzer |

## The password

There is none at first: everybody who reaches the address may watch and
operate. The page *Settings* sets, changes and removes one. Then everybody may
still watch, also recordings, and operating needs the password once per
browser. Ten wrong ones from one address mean waiting 15 minutes.

Whoever forgot it removes it on the machine; the running service notices at
once:

```sh
sudo -u messwerk MESSWERK_DATA=/var/lib/messwerk messwerk remove-password
```

## Commands

| Command | Does |
|---|---|
| `messwerk serve` | serves the web app and runs the instruments |
| `messwerk remove-password` | lets everybody on the network operate again |
| `messwerk healthcheck` | asks the running service for `/readyz` |

`/healthz` and `/readyz` answer as long as the service runs. They say nothing
about the instruments; the pages do.

How a machine is set up: [installation.md](installation.md).

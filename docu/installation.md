# Installation

On the Debian (13 or newer) or Ubuntu (26.04 or newer) machine the devices are
connected to, by cable or through USB/IP. No container: the service needs
`/dev/bus/usb`, `/dev/video*` and `/dev/snd`, where devices come and go.

```sh
deploy/build.sh                     # needs Node from 24 on and Go; writes deploy/out/messwerk
sudo sh deploy/install.sh
```

To build on another computer, copy the folder in between: `scp -r deploy <machine>:`.
`GOARCH=arm64 deploy/build.sh` builds for a Raspberry Pi and the like.

| `install.sh` puts | there |
|---|---|
| the program | `/usr/local/bin/messwerk` |
| the service, as user `messwerk` | `messwerk.service` |
| the settings; kept if they exist | `/etc/messwerk.env` |
| access to the USB devices, for the group `messwerk` | `/etc/udev/rules.d/60-messwerk.rules` |
| ffmpeg and the firmware of sigrok | from the distribution |

It can run again at any time; that is also the update. Recordings and settings
are in `/var/lib/messwerk`; that folder is the whole backup.

Then open `http://<machine>:8830`. There are no accounts. A password is
optional ([configuration.md](configuration.md#the-password)).

## Who can reach it

It is made for a network you trust and speaks plain HTTP. Behind a proxy with
TLS it needs no setting as long as it can also be reached directly
([`MESSWERK_TRUST_PROXY`](configuration.md)). The proxy has to:

- pass streams on at once (nginx: `proxy_buffering off`): the pages, the live
  picture and the sound are answers that never end;
- wait for at least 15 minutes between two bytes of an answer
  (`proxy_read_timeout`): downloads and streams pause at times.

Over HTTP/1.1 a browser keeps at most six connections to one address. A page
needs two or three, so many open tabs wait for each other; a proxy with
HTTP/2 takes the limit away.

## What the way to the devices has to carry

| Device | Mbit/s |
|---|---|
| Multimeter | hardly anything |
| Oscilloscope | up to 250, in short bursts |
| Logic analyzer | 8 per MS/s with channels 0 to 7, 16 with all |
| Camera with MJPEG | 10 to 60 |
| Grabber with uncompressed PAL | 166 |

By cable that is no matter. Over USB/IP the network decides: with 100 Mbit/s
the logic analyzer goes up to about 8 MS/s, and uncompressed PAL does not fit.
A capture that was cut short says so, and *Video* says when pictures are
missing.

## Looking for a fault

```sh
systemctl status messwerk
journalctl -u messwerk -f           # says when a device comes, goes or fails
lsusb | grep -iE '0483:5722|04b[45]:602a|1d50:608|0925:3881|04b4:8613'
ls -l /dev/video* /dev/snd
```

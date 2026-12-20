# The instruments

The manufacturer describes none of its protocols. What is here about the two
Hantek devices was taken from other people's work and checked on the devices on
2026-12-20. The logic analyzer and grabbers with a TV input have not been tried
on real hardware yet.

## Hantek 365 (multimeter)

![The multimeter with its curve](images/meter-desktop.png)

USB `0483:5722`, HID with 64-byte packets: write to endpoint `0x02`, read from
`0x81`. Based on [mp035/hantek-365](https://github.com/mp035/hantek-365) and
[an article on Habr](https://habr.com/ru/articles/903458/).

| Sent | Means | Answer |
|---|---|---|
| `01 0f` | the reading, please | 15 bytes from `a0` on, or `aa`: nothing new |
| `03 <code>` | press a key | `dd` |

`internal/meter/hantek365` knows the codes and the packet. What it has learned:

- The first packets after a change mix the old digits with the new unit, and
  the display needs a moment to settle. A reading counts once two packets in
  a row agree on function, range and flags, and not within 1.3 s of a key
  (temperature 2.5 s).
- The device loses a key now and then. So a range is checked and tried again.
- A change therefore takes two to four seconds. The device is no faster.
- It has no setting for how often it measures: about two readings a second, always. The
  **interval** on the page is messwerk's own (`internal/meter/interval.go`): the display
  shows every reading, the curve and recordings take the one nearest to each step. The
  last 1200 points make the curve, so ten minutes with every reading and 50 days with one
  an hour.

## Hantek DSO-6022BL (oscilloscope)

An FX2 chip with two 8-bit converters and no memory: it only streams. There is
no trigger, no measurement and no offset in it; all of that happens in
`internal/scope`.

| USB id | State |
|---|---|
| `04b4:602a` | just connected, without firmware |
| `04b5:602a` | running Hantek's own firmware |
| `1d50:608e` | running the firmware of sigrok |

### Firmware

It lives in the device's RAM only and is loaded every time the device is
connected. messwerk does that by itself with
[sigrok-firmware-fx2lafw](https://sigrok.org/wiki/Fx2lafw) (GPL), which
Debian and Ubuntu have as a package. messwerk never writes to the EEPROM.

### What it can do

| | |
|---|---|
| Ranges at the input | ±0.5, ±1, ±2.5, ±5 V. With a 10× probe ten times that |
| Sampling | 100 kS/s to 30 MS/s on one channel, up to 16 MS/s on both. messwerk takes the fastest rate at which a screen has at most 25,000 samples |
| Bandwidth | 20 MHz by the data sheet |
| Resolution | 8 bits: about 1 % of the range at best |

**Its ground is the computer's ground.** Never clip the ground lead to
anything that is not at earth potential.

A capture is one queued transfer, so the samples in it are without gaps.
Between two captures nothing is seen; a rare event can be missed. From
50 ms per field on the display rolls without gaps.

The zero point of each range drifts with time and from device to device.
*Set zero…* measures it with the input at ground and keeps it.

Further reading: [Ho-Ro/Hantek6022API](https://github.com/Ho-Ro/Hantek6022API).

The button **H/P** of the 6022BL chooses what it is: *H* (in) the
oscilloscope, *P* (out) the logic analyzer of the next section. It counts when the
device is plugged in, so pull it out and plug it in again after pressing.

## Logic analyzer

![A decoded I²C message](images/logic-desktop.png)

Every box with a bare FX2 chip that streams its pins: the 6022BL at *P*, the
small boards sold as "24 MHz 8 channels", and the first Saleae Logic.

| USB id | State |
|---|---|
| `0925:3881` | the 6022BL at *P*, and Saleae clones, without firmware |
| `04b4:8613` | an FX2 board without an identity of its own |
| `1d50:608d`, `1d50:608c` | running the firmware of sigrok, 8 or 16 channels |

`internal/logic/fx2lafw` loads the firmware into the RAM and speaks its protocol
(the same as [sigrok's driver](https://sigrok.org/wiki/Fx2lafw)): one command
starts a stream of one byte per sample, or two with channels 8 to 15. Nothing is
compressed and the chip has no memory, so the connection has to keep up. If it
does not, the capture ends there and is marked as cut.

- 20 kS/s to 24 MS/s with channels 0 to 7, up to 12 MS/s with all 16.
- At most 16 million samples. They stay in the service's memory; only the last
  capture is kept.
- The trigger is found by messwerk in the stream, and the part before it is kept.
- The inputs take 0 to 5 V and switch at about 1.4 V.

The decoders (`uart.go`, `i2c.go`, `spi.go`) are part of the core and know no
hardware. The one for UART finds out the speed if nobody says it.

## Video

![The live picture and the settings of a camera](images/video-desktop.png)

Everything that Linux offers as a capture device under `/dev/video*`. messwerk
asks the driver what there is (inputs, TV standards, formats, sizes, controls) and
shows just that, so nothing has to be known about a device beforehand.

- A device is recognised by its USB identity (vendor, product and serial number,
  if it has one), and its settings are kept under that.
- It understands Motion JPEG, YUYV, UYVY, NV12, YU12 and GREY. A device with H.264 only is not
  shown.
- The sound card of a grabber is the one on the same USB device.
- **Interlaced** (TV, video tapes): the live picture shows every second line;
  the recording gets 50 full pictures a second.

Tried so far: a microscope camera with an eMPIA chip (`eb1a:2820`, driver
`em28xx`).

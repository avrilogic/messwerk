# 003 — Agents, a logic analyzer and a face of its own

**Status**: in work · **Date**: 2026-12-20

Somebody who takes a device apart to understand it works with an agent at their side: one
holds the probe, the other reads the bytes. For that the agent needs the instruments
itself, and above all one that understands digital signals. The oscilloscope on the
bench has a logic analyzer built in that nothing used so far.

And messwerk should look like what it is, an instrument, first of all on a phone beside
the soldering iron.

## User stories

1. **An agent measures (P1).** I add messwerk to an agent with one line, and it reads the
   multimeter, looks at the oscilloscope and through the microscope.
   - It gets numbers it can work with, and a picture where that says more.
   - What it changes shows on my page at once, and it sees what I change.
   - With a password set it may read without it and change nothing.
   - A device that is not plugged in is named as such. The agent knows that it has no
     hands and has to ask for a probe to be moved.
   - The page *Settings* shows the line to add it with.
2. **Read digital signals (P1).** I clip the logic analyzer to a few pins, and I or an
   agent find out what is said there.
   - Channels, rate, length and a trigger on an edge with a part before it. The capture is
     kept until the next one.
   - Every channel says how often it moved, how fast and how short its shortest pulse was.
   - UART, I²C and SPI are decoded into messages with time and bytes, also again with
     other settings without a new capture. The speed of a UART is found if I do not know
     it.
   - On the page I zoom and move with fingers, mouse or keys, see the bytes on the lines,
     and jump from a message to its place.
   - The capture can be saved as VCD for other programs.
   - If the connection was too slow, the capture is shorter and says so.
3. **A face of its own (P1).** The pages look and work like the front of an instrument.
   - On a phone everything that is needed while measuring is on one screen, in reach of
     the thumb: the picture on top, the values below, the keys at the bottom.
   - A bar at the bottom leads to every instrument and says what each does right now:
     the present reading, stopped, recording for how long, not plugged in.
   - On a computer the same parts stand beside each other, and the important keys of the
     keyboard work.
   - Little rounding, little empty space, colours with one meaning each.

## Limits

- The logic analyzer and the oscilloscope are one box. A button on it decides, and it has
  to be plugged in again after that.
- Nothing is compressed on the way. 24 MS/s need 200 Mbit/s.
- 16 million samples at most, in memory, one capture at a time.

## Later

Keeping captures, comparing two of them, more protocols (1-Wire, CAN, JTAG), a trigger on
a byte, decoding while it captures, the oscilloscope's input as a digital channel.

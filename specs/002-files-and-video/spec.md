# 002 — No database, no accounts, and video

**Status**: in work · **Date**: 2026-12-20

messwerk is an instrument on the bench, reached from the local network by one
household. A PostgreSQL server and personal accounts cost more there than they give:
both go. In their place come a folder with files and one password that can be set or
left out.

And a third kind of device joins the bench: anything that delivers a picture over USB.
A microscope camera, a grabber with a video recorder behind it, a webcam.

## User stories

1. **Just open it (P1).** I open the address and see the instruments, without signing in.
   - Nobody has set a password: everybody on the network may do everything.
   - A password is set: everybody may watch, also recordings. Whoever wants to switch,
     record, rename or delete enters the password once on that browser.
   - The password is set, changed and removed on the page *Settings*. Who forgot it
     removes it on the machine with `messwerk remove-password`.
2. **A picture from any device (P1).** I plug in a camera or a grabber, open *Video* and
   see its picture live.
   - Every device Linux knows as a capture device is in the list; it appears and goes
     without a reload.
   - Inputs (composite, S-Video), TV standard, format, size and rate, and every control
     of the driver (brightness, sharpness, …) can be set, and only what this device has.
   - Every device has settings of its own: picture, sound and when to stop. They are kept
     by its USB identity, not by its number (`/dev/video0`), so they are there again after
     plugging it in anywhere, and one device never changes those of another.
   - Two devices work at the same time.
3. **Sound (P2).** A grabber's sound belongs to its picture: messwerk finds the sound
   card on the same USB device. I can choose another one or none, and listen.
4. **Record (P1).** I record what I see, with sound, close the browser and find the video
   later: play it, download it, rename it, delete it.
   - While it records the picture stays live and its controls work. What would cut the
     recording (input, standard, format) is refused with a reason.
   - If the service or the machine stops, the part up to then can be played.
   - If the device drops out for a moment, the recording goes on when it is back.
5. **Stop by itself (P1).** The tape is at its end at some time in the night. The recording
   stops when the picture has not changed for a time I choose.
   - Noise of a still picture is not a change, a person who moves is. How much counts can
     be set in three steps.
   - While it records I see for how long the picture has been still.
   - No picture at all counts as still.
   - Also: stop after a longest time, and always before the disk is full.
   - The recording says why it ended.
6. **Photo (P2).** One click saves the present picture as a file.
7. **Every device is optional (P1).** Nothing has to be plugged in, and nothing has to be
   set up for a device.
   - Each page says in plain words that its device is not plugged in and what to do, and
     goes on by itself when it is.
   - *Video* without a device says the same; with several it shows all of them to choose
     from.
   - A missing device never hinders the others or the recordings.

## Limits

- Live pictures are JPEGs one after the other. Simple and without delay, 10 to 20 Mbit/s
  per viewer.
- What the way to the device cannot carry does not arrive. Uncompressed PAL needs
  166 Mbit/s; a USB bridge with 100 Mbit/s Ethernet is too slow for that.
- Recording needs ffmpeg 7.1 or newer on the machine. Without it the live picture works
  and recording says what is missing.
- H.264 from the device itself is not offered; such a camera delivers MJPEG, too.

## Later

Several named profiles for one device, cutting, streaming to the outside (RTMP), time lapse, measuring in the picture.

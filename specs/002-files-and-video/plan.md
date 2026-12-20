# Plan 002

## Files instead of PostgreSQL

`MESSWERK_DATA` is one folder:

```
access.json                 password (argon2id) and sessions
scope.json                  zero of the oscilloscope's inputs
video.json                  last settings of every video device
recordings/<id>.json|.csv   recording of the multimeter: what it is, and its points
videos/<id>.json|.mp4       the same for videos
```

- A JSON file is written beside its place and then renamed, so it is always whole.
  Points are appended line by line; a half last line after a crash is ignored.
- The service is the only one that writes, so a mutex replaces transactions. The version
  check stays.
- The ids ascend with time: the newest recordings are the last names in the folder. A
  list reads only the page it shows.
- SQLite was the alternative. It would be a dependency of some megabytes for four lists
  that are read by id, and a video is a file in any case.

## One password instead of accounts

Module `access` replaces `account`. An interceptor lets every `Get…`, `List…` and
`Watch…` through and asks for the password for the rest, so a new call is closed until
its name says that it only reads. Recordings have no owner any more.

## Video

```mermaid
flowchart LR
  subgraph video
    core["core: cameras, setup,<br/>still picture, recording"]
  end
  v4l2["v4l2: /dev/videoN"] -- frames --> core
  sound["ffmpeg: sound card"] -- PCM --> core
  core -- frames and PCM --> rec["ffmpeg: recorder"] --> mp4[(videos/*.mp4)]
  core -- JPEG, PCM --> web["web: /media/…"]
  core --> rpc
  core --> file["file: JSON"]
```

- **messwerk reads the device itself** (V4L2 from Go, no cgo). The predecessor let ffmpeg
  open the device; every change then restarted ffmpeg and cut the recording. Here the
  live picture, the watch over still pictures and the recording are three readers of the
  same frames.
- **ffmpeg only encodes.** It gets one Matroska stream through its standard input, with
  the time each frame and each piece of sound was taken. So both stay together over
  hours although the clocks of grabber and PC differ, and there is no second pipe.
- **MP4 that survives a crash**: `-movflags +hybrid_fragmented` writes fragments and turns
  them into a normal file at the end.
- **Still picture**: the brightness of a grid of 32 × 24 fields, four times a second,
  compared with the grid of the last change. A field averages hundreds of pixels, so
  noise disappears; comparing with the last change and not with the last look finds slow
  movements, too. Several fields must differ, so the clock of a video recorder in the
  corner does not count.
- **Interlaced pictures**: the live picture shows every second line, the recording gets
  50 full pictures a second from `bwdif`.
- **Shape**: TV pictures do not have square pixels. The shape (4:3, 16:9) is shown in the
  browser and written into the file.
- The sound card belongs to the device if both hang on the same USB device in sysfs.

## Dependencies

Gone: pgx, sqlc, go-oidc, oauth2, PostgreSQL. New: none in the program; `ffmpeg` on the
machine.

## Complexity Tracking

| Deviation | Why |
|---|---|
| Plain HTTP for `/media/` beside the contract | `<img>`, `<video>` and downloads need an address; everything under it only reads |

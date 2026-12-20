# Plan 004

- **The rule is in the core** (`meter/interval.go`): `pace` says for every reading whether
  it counts. It keeps to the clock: the reading nearest to the due time counts, half a
  reading early at most, so that 10 s stay 10 s over a day. After a break, or when the
  clock was set back, it starts anew.
- **One pace for curve and recording.** Another function, another interval and the start
  of a recording let the next reading count at once.
- **`WatchMeter` sends the points** of the curve, all in the first answer and then what was
  added. Until now a page made them out of the readings, and each would have had to know
  the rule.
- **Kept in `meter.json`** in the data folder. A recording from before has no interval in
  its file, which means every reading, and that is right.

The alternative, asking the device less often, would have made the display slow and saved
nothing: the cable is there anyway.

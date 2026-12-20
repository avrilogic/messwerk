# 001 — The bench: multimeter and oscilloscope in the browser

**Status**: in work · **Date**: 2026-12-20

Jean has two Hantek instruments that only come with Windows programs: the USB
multimeter 365 and the two-channel USB oscilloscope DSO-6022BL. Both hang on an
Orange Pi at the bench and reach the VM `usb-vm` through steckwerk. messwerk runs
there and makes both usable from any browser in the house.

## User stories

1. **Read the multimeter (P1).** I open the page and see the value large, with unit,
   kind of measurement and range, plus the last minutes as a line.
   - A new reading shows within a second.
   - Too high for the range, or open leads: the page says `OL`, never a number.
   - Minimum, maximum and average since the last reset stand beside it.
2. **Switch the multimeter (P1).** I choose the kind of measurement and the range, or
   automatic range, or measure relative to now.
   - The page shows what the meter reports, not what was asked for.
   - If the meter does not reach the range, the call fails and says so.
3. **See a signal (P1).** I see one or both channels live, on a screen of 10 by 8 fields.
   - Volts and time per field, position, probe factor, AC (mean removed), inverted.
   - Trigger: channel, edge, level, position; automatic, normal or single.
   - Run, stop, single.
   - From 50 ms per field on the trace rolls, without a trigger.
   - Each channel shows peak to peak, minimum, maximum, mean, RMS, frequency, duty cycle.
4. **Find a signal by itself (P2).** "Auto" chooses volts, time and trigger so that two
   to five periods fill the screen. Without a signal it says so and changes nothing.
5. **Set zero (P2).** With the tip on ground, "Zero" measures the offset of a channel in
   every range and remembers it.
6. **Record the multimeter (P2).** I start a recording under a name, close the browser,
   and find the curve later; as a table and as CSV.
   - One recording at a time; while it runs, the kind of measurement stays as it is.
   - If the service stops, the recording ends as "interrupted" and keeps its points.
   - Others do not see my recordings.
7. **Devices come and go (P1).** Pulled out, or the Orange Pi off: the page says so and
   goes on by itself when the device is back. The oscilloscope needs its firmware after
   every plugging in; the service loads it.

## Limits

- Oscilloscope: two channels, 8 bits, ±5 V at the input (±50 V with a 10:1 probe),
  30 MS/s with channel 1 alone, 16 MS/s with both. There is no AC coupling in
  hardware: AC removes the mean by calculation and does not help against a DC
  voltage beyond the range.
- Both instruments exist once. Whoever is signed in shares them; the last change wins.
- The oscilloscope only samples while somebody looks.

## Later

Cursors, FFT and XY, saved waveforms, limits with a notification, the DSO-6022BE.

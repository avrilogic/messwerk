# 004 — An interval for the multimeter

**Status**: done · **Date**: 2026-12-20

The meter delivers about two readings a second. For a battery that takes a day to drain
that is 170,000 points where a few hundred say the same. The manufacturer's program has
an interval to choose; messwerk had none.

## User stories

1. **Choose how often a reading counts (P1).** I set an interval, from every reading to
   one an hour, and the curve and my recordings take one point per interval.
   - The large display goes on showing every reading. So do minimum, mean and maximum: a
     short dip between two points is not lost.
   - The curve reaches back further the longer the interval is, and offers lengths that
     fit.
   - A recording starts with a point at once and says later which interval it has.
   - While a recording runs the interval stays as it is, and the page says why.
   - Everybody on the bench sees the same interval. It is kept beyond a restart.
   - An agent can set it, too.

## Limits

- The device has no such setting. It always measures at its own pace, and messwerk picks
  from its readings. No value is averaged.
- Whole seconds, up to a day. The pages offer up to an hour.

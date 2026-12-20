// Package hantek365 drives the USB multimeter Hantek 365 (0483:5722). Inside
// sits a multimeter chip FS9922-DMM4, whose display the meter passes on.
package hantek365

import (
	"math"
	"strings"

	"messwerk/internal/meter"
)

// A reading is 15 bytes: 0xa0, the sign, four digits, a blank, the place of
// the decimal point, four bytes of flags, a bar, CR and LF.
const (
	packetLength = 15
	startByte    = 0xa0
)

// Flags, by byte.
const (
	flagRelative = 0x04 // byte 8
	flagAC       = 0x08
	flagAuto     = 0x20

	flagNano = 0x02 // byte 9

	flagDiode = 0x04 // byte 10
	flagBeep  = 0x08
	flagMega  = 0x10
	flagKilo  = 0x20
	flagMilli = 0x40
	flagMicro = 0x80

	flagCelsius = 0x02 // byte 11
	flagFarad   = 0x04
	flagOhm     = 0x20
	flagAmpere  = 0x40
	flagVolt    = 0x80
)

// decode reads a packet; ok is false for anything that is no reading.
func decode(b []byte) (r meter.Reading, ok bool) {
	if len(b) != packetLength || b[0] != startByte || b[13] != '\r' || b[14] != '\n' {
		return r, false
	}
	decimals := map[byte]int{'0': 0, '1': 3, '2': 2, '4': 1}
	dec, known := decimals[b[7]]
	if !known {
		return r, false
	}
	sb1, sb2, sb3, sb4 := b[8], b[9], b[10], b[11]
	r.AutoRange, r.Relative = sb1&flagAuto != 0, sb1&flagRelative != 0

	prefix, exponent := "", 0
	switch {
	case sb2&flagNano != 0:
		prefix, exponent = "n", -9
	case sb3&flagMicro != 0:
		prefix, exponent = "µ", -6
	case sb3&flagMilli != 0:
		prefix, exponent = "m", -3
	case sb3&flagKilo != 0:
		prefix, exponent = "k", 3
	case sb3&flagMega != 0:
		prefix, exponent = "M", 6
	}
	pick := func(dc, ac meter.Function) meter.Function {
		if sb1&flagAC != 0 {
			return ac
		}
		return dc
	}
	unit := ""
	switch {
	case sb4&flagVolt != 0 && sb3&flagDiode != 0:
		r.Function, unit = meter.Diode, "V"
	case sb4&flagVolt != 0:
		r.Function, unit = pick(meter.VoltDC, meter.VoltAC), "V"
	case sb4&flagAmpere != 0 && prefix != "":
		r.Function, unit = pick(meter.MilliampDC, meter.MilliampAC), "A"
	case sb4&flagAmpere != 0:
		r.Function, unit = pick(meter.AmpDC, meter.AmpAC), "A"
	case sb4&flagOhm != 0 && sb3&flagBeep != 0:
		r.Function, unit = meter.Continuity, "Ω"
	case sb4&flagOhm != 0:
		r.Function, unit = meter.Ohm, "Ω"
	case sb4&flagFarad != 0:
		r.Function, unit = meter.Capacitance, "F"
	case sb4&flagCelsius != 0:
		r.Function, unit = meter.Temperature, "°C"
	default:
		return r, false
	}
	r.Unit = prefix + unit
	r.Range = rangeName(r.Function, dec, r.Unit)

	digits, count := string(b[2:6]), 0
	for _, c := range digits {
		if c < '0' || c > '9' {
			// "?0:?" above the range; letters with an open thermocouple.
			r.Text, r.Overload = "OL", true
			return r, true
		}
		count = count*10 + int(c-'0')
	}
	r.Text = strings.TrimLeft(digits[:4-dec], "0")
	if r.Text == "" {
		r.Text = "0"
	}
	if dec > 0 {
		r.Text += "." + digits[4-dec:]
	}
	if b[1] == '-' && count != 0 {
		r.Text, count = "-"+r.Text, -count
	}
	// Divided, not multiplied by a fraction: 51.8 mV is then 0.0518 and not
	// 0.051800000000000006.
	if e := exponent - dec; e < 0 {
		r.Value = float64(count) / math.Pow10(-e)
	} else {
		r.Value = float64(count) * math.Pow10(e)
	}
	return r, true
}

// rangeName tells the range from where the decimal point stands: the display
// counts to 6000.
func rangeName(f meter.Function, decimals int, unit string) string {
	switch f {
	case meter.VoltDC, meter.VoltAC, meter.MilliampDC, meter.MilliampAC, meter.Ohm:
	default:
		return ""
	}
	if decimals == 0 {
		if unit == "V" {
			return "800 V"
		}
		return "6000 " + unit
	}
	return [...]string{1: "600", 2: "60", 3: "6"}[decimals] + " " + unit
}

package logic

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// drawn makes a capture out of lines such as "__--_", channel 0 first. A
// blank repeats the sample before, so that columns can be lined up.
func drawn(rate int, lines ...string) *Capture {
	c := &Capture{Settings: Settings{Channels: 1<<len(lines) - 1, Rate: rate}, Samples: len(lines[0])}
	last := -1
	for i := range lines[0] {
		v := 0
		for ch, l := range lines {
			if l[i] == '-' {
				v |= 1 << ch
			}
		}
		if v != last {
			c.changes = append(c.changes, change{uint32(i), uint16(v)})
			last = v
		}
	}
	return c
}

func values(words []Word) string {
	var b strings.Builder
	for _, w := range words {
		fmt.Fprintf(&b, "%02X", w.Value)
		if w.Refused {
			b.WriteByte('!')
		}
		if w.Problem != "" {
			b.WriteString("(" + w.Problem + ")")
		}
		b.WriteByte(' ')
	}
	return strings.TrimSpace(b.String())
}

// serial draws characters with 8 bits; stretch is how many samples a bit has.
func serial(text string, stretch int, tail string) string {
	var b strings.Builder
	b.WriteString(strings.Repeat("-", 3*stretch))
	for i := range len(text) {
		bits := []bool{false}
		for n := range 8 {
			bits = append(bits, text[i]>>n&1 == 1)
		}
		for _, up := range append(bits, true) {
			b.WriteString(strings.Repeat(map[bool]string{true: "-", false: "_"}[up], stretch))
		}
	}
	return b.String() + tail
}

func TestUART(t *testing.T) {
	rest := strings.Repeat("-", 400)
	plain := UART{Bits: 8, Parity: NoParity}
	for name, c := range map[string]struct {
		how  UART
		line string
		want []string
		baud float64
	}{
		"finds the speed":          {plain, serial("messwerk", 10, rest), []string{"6D 65 73 73 77 65 72 6B"}, 115200},
		"at a given speed":         {UART{Bits: 8, Parity: NoParity, Baud: 115200}, serial("Hi", 10, rest), []string{"48 69"}, 115200},
		"a pause ends the message": {plain, serial("Uab", 10, rest) + serial("cd", 10, rest), []string{"55 61 62", "63 64"}, 115200},
		"without a single bit":     {plain, serial("\x0c\xcc\x33\xf0\x3c\xcc", 10, rest), []string{"0C CC 33 F0 3C CC"}, 115200},
		"no stop bit":              {UART{Bits: 8, Parity: NoParity, Baud: 115200}, "---" + strings.Repeat("_", 120) + rest, []string{"00(break)"}, 115200},
		"parity":                   {UART{Bits: 7, Parity: Even, Baud: 115200}, serial("A\xc1", 10, rest), []string{"41 41(wrong parity)"}, 115200},
		"cut off at the end":       {UART{Bits: 8, Parity: NoParity, Baud: 115200}, serial("ab", 10, "")[:190], []string{"61"}, 115200},
	} {
		t.Run(name, func(t *testing.T) {
			list, found, err := c.how.Decode(drawn(1152000, c.line))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range list {
				got = append(got, values(m.Words[0]))
			}
			if !reflect.DeepEqual(got, c.want) || found.Baud != c.baud {
				t.Errorf("got %q at %v, want %q at %v", got, found.Baud, c.want, c.baud)
			}
		})
	}
	if _, _, err := plain.Decode(drawn(1000, rest)); err == nil {
		t.Error("found a speed on a silent line")
	}
	turned := strings.NewReplacer("-", "_", "_", "-").Replace(serial("ok", 10, rest))
	if list, _, err := (UART{Bits: 8, Parity: NoParity, Invert: true}).Decode(drawn(1152000, turned)); err != nil || values(list[0].Words[0]) != "6F 6B" {
		t.Errorf("inverted: %v %v", list, err)
	}
}

// bus draws I²C: a start, every byte with its acknowledge, a stop.
func bus(stop bool, bytes ...int) (scl, sda string) {
	scl, sda = "--", "-_"
	for _, b := range bytes {
		for n := 8; n >= 0; n-- { // bit 0 is the acknowledge
			l := "_"
			if b>>n&1 == 1 {
				l = "-"
			}
			scl += "__--"
			sda += sda[len(sda)-1:] + l + l + l
		}
	}
	if stop {
		return scl + "__---", sda + sda[len(sda)-1:] + "___-"
	}
	return scl + "__--", sda + sda[len(sda)-1:] + "---" // ready for a new start
}

func TestI2C(t *testing.T) {
	const refused = 1
	c1, d1 := bus(true, 0x78<<1, 0x00<<1, 0xaf<<1|refused)
	c2, d2 := bus(false, 0xa0<<1, 0x10<<1)
	c3, d3 := bus(true, 0xa1<<1, 0x42<<1|refused)
	list, _, err := I2C{Clock: 0, Data: 1}.Decode(drawn(1e6, "---"+c1+"----"+c2+c3+"---", "---"+d1+"----"+d2+d3+"---"))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		words    string
		repeated bool
	}{{"78 00 AF!", false}, {"A0 10", false}, {"A1 42!", true}}
	if len(list) != len(want) {
		t.Fatalf("%d messages: %+v", len(list), list)
	}
	for i, w := range want {
		if got := values(list[i].Words[0]); got != w.words || list[i].Repeated != w.repeated || list[i].Open {
			t.Errorf("message %d: %q %+v, want %+v", i, got, list[i], w)
		}
	}

	// The capture ends in the middle.
	c1, d1 = bus(true, 0x78<<1, 0x55<<1)
	list, _, _ = I2C{Clock: 0, Data: 1}.Decode(drawn(1e6, c1[:60], d1[:60]))
	if got := values(list[0].Words[0]); got != "78 0A(incomplete)" || !list[0].Open {
		t.Errorf("cut off: %q %+v", got, list)
	}

	if _, _, err := (I2C{Clock: 1, Data: 1}).Decode(drawn(1e6, "--", "--")); err == nil {
		t.Error("took one channel for both")
	}
}

func TestSPI(t *testing.T) {
	// cs  clk  out  in, in mode 0: 0xA5 out, 0x3C in, then a short one
	cs := "--" + strings.Repeat("_", 34) + "---" + strings.Repeat("_", 14) + "--"
	clk := "---"[:0] + "___" + strings.Repeat("_--_", 8) + "____" + "__" + strings.Repeat("_--_", 3) + "__"
	out, in := "___", "___"
	for n := 7; n >= 0; n-- {
		out += strings.Repeat(map[int]string{0: "_", 1: "-"}[0xa5>>n&1], 4)
		in += strings.Repeat(map[int]string{0: "_", 1: "-"}[0x3c>>n&1], 4)
	}
	out += "______" + strings.Repeat("-", 12) + "__"
	in += strings.Repeat("_", 20)
	n := min(len(cs), len(clk), len(out), len(in))
	c := drawn(1e6, cs[:n], clk[:n], out[:n], in[:n])
	o, i, s := 2, 3, 0
	list, _, err := SPI{Clock: 1, Out: &o, In: &i, Select: &s, Bits: 8}.Decode(c)
	if err != nil || len(list) != 2 {
		t.Fatalf("%v %+v", err, list)
	}
	if a, b := values(list[0].Words[0]), values(list[0].Words[1]); a != "A5" || b != "3C" {
		t.Errorf("got %s and %s", a, b)
	}
	if a := values(list[1].Words[0]); a != "07(incomplete)" {
		t.Errorf("the short one: %s", a)
	}
	// Without a select line the pause separates them; here it is too short.
	list, _, err = SPI{Clock: 1, Out: &o, Bits: 8, LSBFirst: true}.Decode(c)
	if err != nil || len(list) != 1 || values(list[0].Words[0]) != "A5 07(incomplete)" || list[0].Words[1] != nil {
		t.Errorf("without select: %v %+v", err, list)
	}
	if _, _, err := (SPI{Clock: 1, Bits: 8}).Decode(c); err == nil {
		t.Error("decoded without a data line")
	}
}

func TestWave(t *testing.T) {
	c := drawn(1000, "__---_----_--__-")
	w, _ := c.Wave(0, 0)
	if want := []int{2, 5, 6, 10, 11, 13, 15}; !reflect.DeepEqual(w.Edges, want) || w.First {
		t.Errorf("edges %v", w.Edges)
	}
	if w.Level(1) || !w.Level(2) || w.Level(5) || !w.Level(15) {
		t.Error("wrong levels")
	}
	w, _ = c.Wave(0, 2)
	if want := []int{2, 13, 15}; !reflect.DeepEqual(w.Edges, want) {
		t.Errorf("without glitches: %v", w.Edges)
	}
	if _, err := c.Wave(3, 0); err == nil {
		t.Error("returned a channel that was not recorded")
	}
	a := c.Activity()[0]
	if a.Edges != 7 || a.Shortest != 1 || a.High != 10.0/16 || a.Period != 4 {
		t.Errorf("activity %+v", a)
	}
}

func TestWriteVCD(t *testing.T) {
	var b strings.Builder
	if err := drawn(1e6, "--__", "_---").WriteVCD(&b); err != nil {
		t.Fatal(err)
	}
	_, got, _ := strings.Cut(b.String(), "$enddefinitions $end\n")
	if want := "#0\n1!\n0\"\n#1000\n1\"\n#2000\n0!\n#4000\n"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestColumns(t *testing.T) {
	c := drawn(1000, "____----", "-_-_-_-_")
	got, err := c.Columns(0, 8, 4)
	if want := []Column{{Low: 3, High: 2}, {Low: 3, High: 2}, {Low: 2, High: 3}, {Low: 2, High: 3}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v %v", got, err)
	}
	// Closer than the samples: every strip has one level.
	got, _ = c.Columns(3, 5, 4)
	if want := []Column{{Low: 3}, {Low: 3}, {High: 3}, {High: 3}}; !reflect.DeepEqual(got, want) {
		t.Errorf("close: %+v", got)
	}
	for _, p := range [][3]int{{-1, 4, 4}, {4, 4, 4}, {0, 9, 4}, {0, 8, 0}} {
		if _, err := c.Columns(p[0], p[1], p[2]); err == nil {
			t.Errorf("drew %v", p)
		}
	}
}

func TestCheck(t *testing.T) {
	ok := Defaults()
	for name, bad := range map[string]func(*Settings){
		"no channel":           func(s *Settings) { s.Channels = 0 },
		"odd rate":             func(s *Settings) { s.Rate = 1234 },
		"too fast":             func(s *Settings) { s.Channels, s.Rate, s.Length = 0x100, 24e6, time.Millisecond },
		"too long":             func(s *Settings) { s.Length = time.Hour },
		"too short":            func(s *Settings) { s.Length = time.Microsecond },
		"trigger not there":    func(s *Settings) { s.Trigger = Trigger{Rising, 9} },
		"nothing after it":     func(s *Settings) { s.Before = 1 },
		"trigger on a feeling": func(s *Settings) { s.Trigger = Trigger{"soon", 1} },
	} {
		s := ok
		bad(&s)
		if s.Check() == nil {
			t.Errorf("accepted: %s", name)
		}
	}
	if err := ok.Check(); err != nil {
		t.Error(err)
	}
}

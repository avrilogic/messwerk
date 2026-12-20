package logic

import (
	"bufio"
	"fmt"
	"io"
)

// WriteVCD writes the capture as a value change dump, which PulseView, GTKWave
// and others open.
func (c *Capture) WriteVCD(w io.Writer) error {
	b := bufio.NewWriterSize(w, 64<<10)
	fmt.Fprintf(b, "$date %s $end\n$version messwerk $end\n$timescale 1 ns $end\n$scope module messwerk $end\n", c.At.Format("2006-01-02 15:04:05"))
	for ch := range Channels {
		if c.Settings.Channels>>ch&1 == 1 {
			fmt.Fprintf(b, "$var wire 1 %c D%d $end\n", '!'+rune(ch), ch)
		}
	}
	fmt.Fprint(b, "$upscope $end\n$enddefinitions $end\n")
	// Rounded one by one, so that nothing adds up.
	at := func(sample int) int64 { return int64(sample) * 1_000_000_000 / int64(c.Settings.Rate) }
	last := uint16(0)
	for i, x := range c.changes {
		turned := (x.levels ^ last) & c.Settings.Channels
		if i == 0 {
			turned = c.Settings.Channels
		}
		last = x.levels
		fmt.Fprintf(b, "#%d\n", at(int(x.at)))
		for ch := range Channels {
			if turned>>ch&1 == 1 {
				b.WriteByte('0' + byte(x.levels>>ch&1))
				b.WriteByte('!' + byte(ch))
				b.WriteByte('\n')
			}
		}
	}
	fmt.Fprintf(b, "#%d\n", at(c.Samples))
	return b.Flush()
}

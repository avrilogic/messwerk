package fx2lafw

import (
	"reflect"
	"testing"

	"messwerk/internal/logic"
)

func TestOrder(t *testing.T) {
	for _, c := range []struct {
		rate int
		wide bool
		want []byte
	}{
		{24e6, false, []byte{0x40, 0, 1}},
		{16e6, false, []byte{0x40, 0, 2}},
		{12e6, true, []byte{0x60, 0, 3}},
		{1e6, false, []byte{0x40, 0, 47}},
		{100e3, false, []byte{0x40, 1, 0xdf}},
		{20e3, true, []byte{0x20, 5, 0xdb}}, // too slow for the fast clock
	} {
		got, err := order(logic.Plan{Rate: c.rate, Wide: c.wide})
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%d: % x %v, want % x", c.rate, got, err, c.want)
		}
	}
	for _, r := range logic.Rates {
		if _, err := order(logic.Plan{Rate: r}); err != nil {
			t.Errorf("%d: %v", r, err)
		}
	}
}

func TestSizes(t *testing.T) {
	if s := sizes(logic.Plan{Rate: 24e6}); len(s) != 128 || s[0] != 64<<10 {
		t.Errorf("fast: %d of %d", len(s), s[0])
	}
	if s := sizes(logic.Plan{Rate: 20e3, Samples: 2000}); len(s) != 4 || s[0] != 512 {
		t.Errorf("slow and short: %v", s)
	}
}

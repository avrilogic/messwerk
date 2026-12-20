package v4l2

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"messwerk/internal/video"
)

// The numbers and structures of linux/videodev2.h on 64-bit systems. A
// structure is a piece of memory here, read and written at its offsets.

const (
	queryCap       = 0x80685600
	enumFmt        = 0xc0405602
	getFmt         = 0xc0d05604
	setFmt         = 0xc0d05605
	reqBufs        = 0xc0145608
	queryBuf       = 0xc0585609
	queueBuf       = 0xc058560f
	dequeueBuf     = 0xc0585611
	streamOn       = 0x40045612
	streamOff      = 0x40045613
	getParm        = 0xc0cc5615
	setParm        = 0xc0cc5616
	getStd         = 0x80085617
	setStd         = 0x40085618
	enumStd        = 0xc0485619
	enumInput      = 0xc050561a
	getCtrl        = 0xc008561b
	setCtrl        = 0xc008561c
	queryCtrl      = 0xc0445624
	queryMenu      = 0xc02c5625
	getInput       = 0x80045626
	setInput       = 0xc0045627
	enumFrameSizes = 0xc02c564a
	enumIntervals  = 0xc034564b

	capture = 1 // the type of every buffer here
	mapped  = 1 // V4L2_MEMORY_MMAP

	capCapture   = 0x00000001
	capStreaming = 0x04000000
	capDevice    = 0x80000000

	flagError     = 0x0040
	flagMonotonic = 0x2000
	flagClock     = 0xe000

	buffers = 6
)

var le = binary.NativeEndian

func ioctl(fd int, request uint, arg unsafe.Pointer) error {
	for {
		_, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(request), uintptr(arg))
		switch e {
		case 0:
			return nil
		case unix.EINTR:
			continue
		case unix.ENODEV:
			return errors.New("the device was unplugged")
		case unix.EBUSY:
			return errors.New("another program is using the device")
		}
		return e
	}
}

// call is ioctl with a structure.
func call(fd int, request uint, b []byte) error { return ioctl(fd, request, unsafe.Pointer(&b[0])) }

func fourcc(s string) uint32 { return le.Uint32([]byte(s)) }
func code(b []byte) string   { return string(b[:4]) }

// Devices implements video.Devices.
type Devices struct {
	mu    sync.Mutex
	nodes map[string]node // by the id of its source
}

var _ video.Devices = (*Devices)(nil)

// node is a file in /dev that delivers pictures.
type node struct {
	path   string
	source video.Source
}

// Run implements video.Devices. It looks at sysfs once a second, which
// costs nothing and also works where udev's messages do not arrive.
func (d *Devices) Run(ctx context.Context, plugged func(video.Plugged)) {
	known := map[string]*identity{} // by what makes a node unique; nil: not for us
	var last video.Plugged
	for first := true; ; first = false {
		sounds := soundCards()
		nodes, p := d.scan(known, sounds), video.Plugged{}
		for _, c := range sounds {
			p.Cards = append(p.Cards, c.card)
		}
		d.mu.Lock()
		d.nodes = nodes
		d.mu.Unlock()
		for _, n := range nodes {
			p.Sources = append(p.Sources, n.source)
		}
		slices.SortFunc(p.Sources, func(a, b video.Source) int { return strings.Compare(a.ID, b.ID) })
		if first || !slices.Equal(p.Sources, last.Sources) || !slices.Equal(p.Cards, last.Cards) {
			plugged(p)
			last = p
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func read(parts ...string) string {
	b, _ := os.ReadFile(filepath.Join(parts...))
	return strings.TrimSpace(string(b))
}

// identity is what a node said about itself when it was new.
type identity struct {
	source video.Source
	usb    string // directory of the USB device; empty for others
}

// scan finds the capture devices. Every node is opened once only, when it is
// new: opening resets some devices.
func (d *Devices) scan(known map[string]*identity, sounds []soundCard) map[string]node {
	dirs, _ := filepath.Glob("/sys/class/video4linux/video*")
	// By number, so of two equal devices the first one keeps its id.
	slices.SortFunc(dirs, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	found, present := map[string]node{}, map[string]bool{}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue // unplugged while we looked
		}
		path := "/dev/" + name
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		key := fmt.Sprint(real, read(dir, "dev"), usbNumber(real), info.ModTime().UnixNano())
		present[key] = true
		who, seen := known[key]
		if !seen {
			if who, err = identify(dir, real, path); err != nil {
				// udev has not given us the file yet, or another program
				// holds it: look again next time.
				slog.Debug("look at a video device", "path", path, "err", err)
				continue
			}
			known[key] = who
		}
		if who == nil {
			continue
		}
		s := who.source
		for _, c := range sounds { // can come later than the picture
			if who.usb != "" && c.usb == who.usb {
				s.Card = c.card.ID
			}
		}
		for i := 2; ; i++ {
			if _, taken := found[s.ID]; !taken {
				break
			}
			s.ID = who.source.ID + "-" + strconv.Itoa(i)
		}
		found[s.ID] = node{path: path, source: s}
	}
	for key := range known {
		if !present[key] {
			delete(known, key)
		}
	}
	return found
}

// usbDir is the directory of the USB device something belongs to.
func usbDir(real string) string {
	for dir := real; len(dir) > 1; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "idVendor")); err == nil {
			return dir
		}
	}
	return ""
}

func usbNumber(real string) string {
	if dir := usbDir(real); dir != "" {
		return read(dir, "devnum")
	}
	return ""
}

// identify describes a node; nil if it delivers no pictures.
func identify(dir, real, path string) (*identity, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(fd)
	b := make([]byte, 104)
	if err := call(fd, queryCap, b); err != nil {
		return nil, err
	}
	caps := le.Uint32(b[84:])
	if caps&capDevice != 0 {
		caps = le.Uint32(b[88:])
	}
	if caps&capCapture == 0 || caps&capStreaming == 0 {
		return nil, nil
	}
	driver, name := label(b[:16]), label(b[16:48])
	s := video.Source{Name: name, ID: slug(driver + "-" + name), Detail: driver + ", " + path}
	usb := usbDir(real)
	if usb != "" {
		id := read(usb, "idVendor") + ":" + read(usb, "idProduct")
		s.ID = slug(id + "-" + read(usb, "serial"))
		s.Detail = "USB " + id + ", " + s.Detail
		// The name in the device is often better than the driver's.
		if product := read(usb, "product"); product != "" && !strings.Contains(name, product) && len(name) < 8 {
			s.Name = product
		}
	}
	if i := read(dir, "index"); i != "" && i != "0" {
		s.ID += "-n" + i
	}
	return &identity{source: s, usb: usb}, nil
}

type soundCard struct {
	card video.Card
	usb  string
}

var cardLine = regexp.MustCompile(`(?m)^ *(\d+) \[[^\]]*\]: .*? - (.*)$`)

// soundCards returns every card that can record.
func soundCards() []soundCard {
	names := map[string]string{}
	for _, m := range cardLine.FindAllStringSubmatch(read("/proc/asound/cards"), -1) {
		names[m[1]] = m[2]
	}
	dirs, _ := filepath.Glob("/sys/class/sound/card*")
	var list []soundCard
	for _, dir := range dirs {
		number := strings.TrimPrefix(filepath.Base(dir), "card")
		if inputs, _ := filepath.Glob("/dev/snd/pcmC" + number + "D*c"); len(inputs) == 0 {
			continue
		}
		id := read(dir, "id")
		if id == "" {
			continue
		}
		c := soundCard{card: video.Card{ID: id, Name: names[number]}}
		if c.card.Name == "" {
			c.card.Name = id
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			c.usb = usbDir(real)
		}
		list = append(list, c)
	}
	return list
}

// Open implements video.Devices.
func (d *Devices) Open(id string) (video.Device, error) {
	d.mu.Lock()
	n, ok := d.nodes[id]
	d.mu.Unlock()
	if !ok {
		return nil, errors.New("the device was unplugged")
	}
	fd, err := unix.Open(n.path, unix.O_RDWR|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, unix.EBUSY) {
			return nil, errors.New("another program is using the device")
		}
		return nil, fmt.Errorf("open %s: %w", n.path, err)
	}
	return &device{fd: fd}, nil
}

// device implements video.Device.
type device struct {
	// mu keeps Set and Close apart; the file's number must not be used after
	// it was closed.
	mu sync.Mutex
	fd int
}

func (d *device) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	err := unix.Close(d.fd)
	d.fd = -1
	return err
}

// standard is a TV standard of the driver.
type standard struct {
	id   uint64
	name string
}

func (d *device) standards() (list []standard) {
	for i := range uint32(64) {
		b := make([]byte, 72)
		le.PutUint32(b, i)
		if call(d.fd, enumStd, b) != nil {
			return list
		}
		list = append(list, standard{le.Uint64(b[8:]), label(b[16:40])})
	}
	return list
}

// automatic stands for several standards at once, which some drivers begin
// with. It cannot be chosen, only kept.
const automatic = "Automatic"

// standard returns the name of the present one; empty if the input has none.
func (d *device) standard(list []standard) string {
	b := make([]byte, 8)
	if len(list) == 0 || call(d.fd, getStd, b) != nil {
		return ""
	}
	now := le.Uint64(b)
	for _, s := range list {
		if s.id == now {
			return s.name
		}
	}
	if now == 0 {
		return ""
	}
	return automatic
}

func (d *device) format() ([]byte, error) {
	b := make([]byte, 208)
	le.PutUint32(b, capture)
	return b, call(d.fd, getFmt, b)
}

// The picture inside of a format structure.
const (
	atWidth  = 8
	atHeight = 12
	atCode   = 16
	atField  = 20
	atStride = 24
)

func interlaced(field uint32) bool {
	return field == 4 || field == 8 || field == 9 // both halves in one picture
}

// Apply implements video.Device.
func (d *device) Apply(m video.Mode) error {
	input := make([]byte, 4)
	if call(d.fd, getInput, input) == nil && int(le.Uint32(input)) != m.Input {
		le.PutUint32(input, uint32(m.Input))
		if err := call(d.fd, setInput, input); err != nil && !errors.Is(err, unix.EINVAL) {
			return fmt.Errorf("choose the input: %w", err)
		}
	}
	if m.Standard != "" {
		list := d.standards()
		if i := slices.IndexFunc(list, func(s standard) bool { return s.name == m.Standard }); i >= 0 {
			b := le.AppendUint64(nil, list[i].id)
			if err := call(d.fd, setStd, b); err != nil {
				return fmt.Errorf("set the TV standard: %w", err)
			}
		}
	}
	b, err := d.format()
	if err != nil {
		return fmt.Errorf("read the format: %w", err)
	}
	le.PutUint32(b[atWidth:], uint32(m.Width))
	le.PutUint32(b[atHeight:], uint32(m.Height))
	if _, ok := names[m.Format]; ok {
		le.PutUint32(b[atCode:], fourcc(m.Format))
	}
	clear(b[atField : atStride+184]) // the driver knows the rest better
	if err := call(d.fd, setFmt, b); err != nil {
		return fmt.Errorf("set the format: %w", err)
	}
	if m.Rate > 0 {
		p := make([]byte, 204)
		le.PutUint32(p, capture)
		if call(d.fd, getParm, p) == nil {
			le.PutUint32(p[12:], 1000)
			le.PutUint32(p[16:], uint32(m.Rate*1000+0.5))
			_ = call(d.fd, setParm, p) // not every driver lets us choose
		}
	}
	return nil
}

func (d *device) rate() float64 {
	p := make([]byte, 204)
	le.PutUint32(p, capture)
	if call(d.fd, getParm, p) != nil {
		return 0
	}
	return perSecond(p[12:])
}

// perSecond reads a duration of one frame as a fraction.
func perSecond(b []byte) float64 {
	n, m := le.Uint32(b), le.Uint32(b[4:])
	if n == 0 || m == 0 {
		return 0
	}
	return float64(int(float64(m)/float64(n)*1000+0.5)) / 1000
}

// State implements video.Device.
func (d *device) State() (m video.Mode, o video.Options, err error) {
	f, err := d.format()
	if err != nil {
		return m, o, fmt.Errorf("read the format: %w", err)
	}
	if _, ok := names[code(f[atCode:])]; !ok {
		// It is set to a format we cannot read; take the best it has.
		list := d.formats("", video.Size{Width: 640, Height: 480})
		if len(list) == 0 {
			return m, o, errors.New("the device delivers its pictures in no format messwerk can read")
		}
		if err := d.Apply(video.Mode{Format: list[0].Code, Width: int(le.Uint32(f[atWidth:])), Height: int(le.Uint32(f[atHeight:]))}); err != nil {
			return m, o, err
		}
		if f, err = d.format(); err != nil {
			return m, o, err
		}
	}
	stds := d.standards()
	m = video.Mode{
		Standard: d.standard(stds), Format: code(f[atCode:]),
		Width: int(le.Uint32(f[atWidth:])), Height: int(le.Uint32(f[atHeight:])), Rate: d.rate(),
	}
	if m.Standard == automatic {
		m.Rate = 0 // the driver names the rate of one of them, which is a guess
	}
	input := make([]byte, 4)
	if call(d.fd, getInput, input) == nil {
		m.Input = int(le.Uint32(input))
	}
	for i := range uint32(64) {
		b := make([]byte, 80)
		le.PutUint32(b, i)
		if call(d.fd, enumInput, b) != nil {
			break
		}
		o.Inputs = append(o.Inputs, video.Input{Index: int(i), Name: label(b[4:36])})
	}
	if m.Standard != "" {
		if m.Standard == automatic {
			o.Standards = append(o.Standards, automatic)
		}
		for _, s := range stds {
			o.Standards = append(o.Standards, s.name)
		}
	}
	o.Formats = d.formats(m.Standard, video.Size{Width: m.Width, Height: m.Height})
	o.Controls = d.controls()
	o.Interlaced = interlaced(le.Uint32(f[atField:]))
	return m, o, nil
}

// formats returns those the core can read, the best first.
func (d *device) formats(standard string, now video.Size) (list []video.Format) {
	for i := range uint32(64) {
		b := make([]byte, 64)
		le.PutUint32(b, i)
		le.PutUint32(b[4:], capture)
		if call(d.fd, enumFmt, b) != nil {
			break
		}
		c := code(b[44:])
		if name, ok := names[c]; ok {
			list = append(list, video.Format{Code: c, Name: name, Sizes: d.sizes(c, standard, now)})
		}
	}
	slices.SortStableFunc(list, func(a, b video.Format) int {
		return slices.Index(video.Formats, a.Code) - slices.Index(video.Formats, b.Code)
	})
	return list
}

func (d *device) sizes(format, standard string, now video.Size) (list []video.Size) {
	for i := range uint32(64) {
		b := make([]byte, 44)
		le.PutUint32(b, i)
		copy(b[4:], format)
		if call(d.fd, enumFrameSizes, b) != nil {
			break
		}
		v := func(n int) int { return int(le.Uint32(b[12+4*n:])) }
		if le.Uint32(b[8:]) != 1 { // a range instead of a list
			list = choose(span{v(0), v(1), v(2)}, span{v(3), v(4), v(5)}, standard)
			break
		}
		list = append(list, video.Size{Width: v(0), Height: v(1)})
	}
	if len(list) == 0 {
		list = fixed(standard, now)
	}
	for i := range list {
		list[i].Rates = d.rates(format, list[i])
	}
	sortSizes(list)
	return list
}

func (d *device) rates(format string, s video.Size) (list []float64) {
	for i := range uint32(64) {
		b := make([]byte, 52)
		le.PutUint32(b, i)
		copy(b[4:], format)
		le.PutUint32(b[8:], uint32(s.Width))
		le.PutUint32(b[12:], uint32(s.Height))
		if call(d.fd, enumIntervals, b) != nil {
			break
		}
		if le.Uint32(b[16:]) != 1 { // a range: its ends and what lies between
			fast, slow := perSecond(b[20:]), perSecond(b[28:])
			for _, r := range []float64{120, 100, 60, 50, 30, 25, 20, 15, 10, 5, 1} {
				if r <= fast && r >= slow {
					list = append(list, r)
				}
			}
			break
		}
		if r := perSecond(b[20:]); r > 0 && !slices.Contains(list, r) {
			list = append(list, r)
		}
	}
	slices.SortFunc(list, func(a, b float64) int {
		if a > b {
			return -1
		}
		return 1
	})
	return list
}

// Kinds and flags of controls.
const (
	ctrlInteger = 1
	ctrlBoolean = 2
	ctrlMenu    = 3
	ctrlButton  = 4
	ctrlIntMenu = 9

	ctrlDisabled  = 0x0001
	ctrlGrabbed   = 0x0002
	ctrlReadOnly  = 0x0004
	ctrlInactive  = 0x0010
	ctrlWriteOnly = 0x0040
	ctrlNext      = 0x80000000
)

// controls returns what can be adjusted. Kinds nobody can operate on a page
// (strings, arrays, masks) are left out.
func (d *device) controls() (list []video.Control) {
	for id := uint32(0); len(list) < 200; {
		b := make([]byte, 68)
		le.PutUint32(b, id|ctrlNext)
		if call(d.fd, queryCtrl, b) != nil {
			break
		}
		id = le.Uint32(b)
		kind, flags := le.Uint32(b[4:]), le.Uint32(b[56:])
		signed := func(at int) int64 { return int64(int32(le.Uint32(b[at:]))) }
		c := video.Control{
			ID: id, Name: label(b[8:40]), Min: signed(40), Max: signed(44), Step: max(signed(48), 1), Default: signed(52),
			Inactive: flags&(ctrlInactive|ctrlGrabbed) != 0,
		}
		switch kind {
		case ctrlInteger:
			c.Kind = video.Slider
		case ctrlBoolean:
			c.Kind = video.Switch
		case ctrlMenu, ctrlIntMenu:
			c.Kind = video.Menu
			c.Choices = d.choices(c, kind)
		case ctrlButton:
			c.Kind = video.Button
			c.Min, c.Max = 0, 1
		}
		if c.Kind == 0 || flags&(ctrlDisabled|ctrlReadOnly) != 0 || c.Kind != video.Button && flags&ctrlWriteOnly != 0 {
			continue
		}
		if c.Kind != video.Button {
			v := make([]byte, 8)
			le.PutUint32(v, id)
			if call(d.fd, getCtrl, v) != nil {
				continue
			}
			c.Value = int64(int32(le.Uint32(v[4:])))
		}
		list = append(list, c)
	}
	return list
}

func (d *device) choices(c video.Control, kind uint32) (list []video.Choice) {
	for i := c.Min; i <= c.Max && len(list) < 100; i++ {
		b := make([]byte, 44)
		le.PutUint32(b, c.ID)
		le.PutUint32(b[4:], uint32(i))
		if call(d.fd, queryMenu, b) != nil {
			continue // a gap in the menu
		}
		name := label(b[8:40])
		if kind == ctrlIntMenu {
			name = strconv.FormatInt(int64(le.Uint64(b[8:])), 10)
		}
		list = append(list, video.Choice{Value: i, Name: name})
	}
	return list
}

// Set implements video.Device.
func (d *device) Set(control uint32, value int64) ([]video.Control, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.fd < 0 {
		return nil, errors.New("the device was closed")
	}
	b := make([]byte, 8)
	le.PutUint32(b, control)
	le.PutUint32(b[4:], uint32(int32(value)))
	if err := call(d.fd, setCtrl, b); err != nil {
		return nil, err
	}
	return d.controls(), nil
}

// layout is how the lines of a format lie in memory: bytes of one line
// without what the driver adds, and lines of all planes.
func layout(format string, w, h int) (width, lines int) {
	switch format {
	case "YUYV", "UYVY":
		return 2 * w, h
	case "NV12":
		return w, h * 3 / 2
	}
	return w, h
}

// Stream implements video.Device.
func (d *device) Stream(ctx context.Context, frame func(video.Frame)) error {
	f, err := d.format()
	if err != nil {
		return err
	}
	proto := video.Frame{Format: code(f[atCode:]), Width: int(le.Uint32(f[atWidth:])), Height: int(le.Uint32(f[atHeight:]))}
	stride := int(le.Uint32(f[atStride:]))
	if proto.Format == "YU12" {
		stride = 0 // its planes have different lines; every driver sends them tight
	}

	req := make([]byte, 20)
	le.PutUint32(req, buffers)
	le.PutUint32(req[4:], capture)
	le.PutUint32(req[8:], mapped)
	if err := call(d.fd, reqBufs, req); err != nil {
		return fmt.Errorf("ask for memory: %w", err)
	}
	buffer := func(i uint32) []byte {
		b := make([]byte, 88)
		le.PutUint32(b, i)
		le.PutUint32(b[4:], capture)
		le.PutUint32(b[60:], mapped)
		return b
	}
	var memory [][]byte
	defer func() {
		for _, m := range memory {
			_ = unix.Munmap(m)
		}
		le.PutUint32(req, 0)
		_ = call(d.fd, reqBufs, req)
	}()
	for i := range le.Uint32(req) {
		b := buffer(i)
		if err := call(d.fd, queryBuf, b); err != nil {
			return fmt.Errorf("ask for memory: %w", err)
		}
		m, err := unix.Mmap(d.fd, int64(le.Uint32(b[64:])), int(le.Uint32(b[72:])), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		if err != nil {
			return fmt.Errorf("map memory: %w", err)
		}
		memory = append(memory, m)
		if err := call(d.fd, queueBuf, buffer(i)); err != nil {
			return fmt.Errorf("queue memory: %w", err)
		}
	}
	kind := le.AppendUint32(nil, capture)
	if err := call(d.fd, streamOn, kind); err != nil {
		if errors.Is(err, unix.ENOSPC) {
			return errors.New("the USB connection is too slow for this format and size; choose a smaller one")
		}
		return fmt.Errorf("start the pictures: %w", err)
	}
	defer func() { _ = call(d.fd, streamOff, kind) }()

	for ctx.Err() == nil {
		// Wait a little and look at ctx again; a source without a signal may
		// never deliver anything.
		poll := []unix.PollFd{{Fd: int32(d.fd), Events: unix.POLLIN}}
		if n, err := unix.Poll(poll, 200); err != nil && !errors.Is(err, unix.EINTR) {
			return err
		} else if n <= 0 {
			continue
		}
		b := buffer(0)
		err := call(d.fd, dequeueBuf, b)
		if errors.Is(err, unix.EAGAIN) {
			continue
		}
		if err != nil {
			return fmt.Errorf("the pictures stopped: %w", err)
		}
		index, used, flags := le.Uint32(b), int(le.Uint32(b[8:])), le.Uint32(b[12:])
		if int(index) >= len(memory) {
			return errors.New("the driver returned memory that is not ours")
		}
		data := memory[index][:min(used, len(memory[index]))]
		out := proto
		out.At = taken(flags, b)
		switch {
		case flags&flagError != 0 || used == 0:
			out.Data = nil // damaged on the way
		case video.Compressed(out.Format):
			out.Data = whole(data)
		default:
			width, lines := layout(out.Format, out.Width, out.Height)
			out.Data = tight(data, stride, width, lines)
		}
		if err := call(d.fd, queueBuf, buffer(index)); err != nil {
			return fmt.Errorf("the pictures stopped: %w", err)
		}
		if out.Data != nil {
			frame(out)
		}
	}
	return ctx.Err()
}

// taken is when the driver got the frame.
func taken(flags uint32, b []byte) time.Time {
	now := time.Now()
	if flags&flagClock != flagMonotonic {
		return now
	}
	var mono unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC, &mono) != nil {
		return now
	}
	at := time.Duration(le.Uint64(b[24:]))*time.Second + time.Duration(le.Uint64(b[32:]))*time.Microsecond
	if age := time.Duration(mono.Nano()) - at; age > 0 && age < time.Second {
		return now.Add(-age)
	}
	return now
}

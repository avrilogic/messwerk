package usbfs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The structures and numbers of linux/usbdevice_fs.h on 64-bit systems.

type ctrlTransfer struct {
	requestType, request uint8
	value, index, length uint16
	timeout              uint32
	data                 unsafe.Pointer
}

type bulkTransfer struct {
	endpoint, length, timeout uint32
	data                      unsafe.Pointer
}

type urb struct {
	kind, endpoint      uint8
	status              int32
	flags               uint32
	buffer              unsafe.Pointer
	length, actual      int32
	startFrame, packets int32
	errors              int32
	signal              uint32
	context             uintptr
}

const (
	ioControl   = 0xc0185500
	ioBulk      = 0xc0185502
	ioSubmit    = 0x8038550a
	ioDiscard   = 0x550b
	ioReap      = 0x4008550c
	ioReapNow   = 0x4008550d
	ioClaim     = 0x8004550f
	ioClearHalt = 0x80045515

	urbBulk = 3
)

// The layouts above are only right with 64-bit pointers.
const _ = -(unsafe.Sizeof(urb{}) ^ 56)
const _ = -(unsafe.Sizeof(ctrlTransfer{}) ^ 24)
const _ = -(unsafe.Sizeof(bulkTransfer{}) ^ 24)

// List returns every USB device that is plugged in.
func List() ([]Info, error) {
	dirs, err := filepath.Glob("/sys/bus/usb/devices/*/idVendor")
	if err != nil {
		return nil, err
	}
	var list []Info
	for _, d := range dirs {
		dir := filepath.Dir(d)
		number := func(name string, base int) uint64 {
			b, _ := os.ReadFile(filepath.Join(dir, name))
			n, _ := strconv.ParseUint(strings.TrimSpace(string(b)), base, 16)
			return n
		}
		bus, dev := number("busnum", 10), number("devnum", 10)
		if bus == 0 || dev == 0 {
			continue // unplugged while we looked
		}
		list = append(list, Info{
			Vendor: uint16(number("idVendor", 16)), Product: uint16(number("idProduct", 16)),
			Revision: uint16(number("bcdDevice", 16)),
			Path:     fmt.Sprintf("/dev/bus/usb/%03d/%03d", bus, dev),
		})
	}
	return list, nil
}

// Device is an open USB device.
type Device struct{ fd int }

// Open opens the device's file and claims an interface.
func Open(path string, iface uint32) (*Device, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	d := &Device{fd}
	if err := d.ioctl(ioClaim, unsafe.Pointer(&iface)); err != nil {
		d.Close()
		if errors.Is(err, unix.EBUSY) {
			return nil, errors.New("another program is using the device")
		}
		return nil, fmt.Errorf("claim the interface: %w", err)
	}
	return d, nil
}

// Close gives the device back. Reads that still wait are cancelled.
func (d *Device) Close() error { return unix.Close(d.fd) }

func (d *Device) ioctl(request uint, arg unsafe.Pointer) error {
	_, err := d.call(request, arg)
	return err
}

func (d *Device) call(request uint, arg unsafe.Pointer) (int, error) {
	for {
		n, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(d.fd), uintptr(request), uintptr(arg))
		switch e {
		case 0:
			return int(n), nil
		case unix.EINTR:
			continue
		case unix.ENODEV, unix.ESHUTDOWN:
			return 0, ErrGone
		case unix.ETIMEDOUT:
			return 0, ErrTimeout
		}
		return 0, e
	}
}

// Control makes a control transfer without an answer, or with one in data if
// requestType has bit 7 set.
func (d *Device) Control(requestType, request uint8, value, index uint16, data []byte, timeout time.Duration) error {
	t := ctrlTransfer{
		requestType: requestType, request: request, value: value, index: index,
		length: uint16(len(data)), timeout: uint32(timeout.Milliseconds()), data: unsafe.Pointer(unsafe.SliceData(data)),
	}
	return d.ioctl(ioControl, unsafe.Pointer(&t))
}

// Bulk reads from or writes to an endpoint and returns how many bytes it were.
func (d *Device) Bulk(endpoint uint8, data []byte, timeout time.Duration) (int, error) {
	t := bulkTransfer{
		endpoint: uint32(endpoint), length: uint32(len(data)), timeout: uint32(timeout.Milliseconds()),
		data: unsafe.Pointer(unsafe.SliceData(data)),
	}
	return d.call(ioBulk, unsafe.Pointer(&t))
}

// ClearHalt puts an endpoint back to its start.
func (d *Device) ClearHalt(endpoint uint8) error {
	e := uint32(endpoint)
	return d.ioctl(ioClearHalt, unsafe.Pointer(&e))
}

// Queue holds reads that wait in the kernel, so that the device can go on
// sending while we are busy with what came before. They finish in order.
type Queue struct {
	d    *Device
	mem  []byte // outside of Go's heap, because the kernel keeps the addresses
	urbs []*urb
	data [][]byte
	out  []bool // waits in the kernel
	next int
	last int
}

// Queue starts one read per size.
func (d *Device) Queue(endpoint uint8, sizes ...int) (*Queue, error) {
	const head = int(unsafe.Sizeof(urb{})+63) &^ 63
	total := head * len(sizes)
	for _, n := range sizes {
		total += n
	}
	mem, err := unix.Mmap(-1, 0, total, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANONYMOUS)
	if err != nil {
		return nil, fmt.Errorf("memory for %d bytes: %w", total, err)
	}
	q := &Queue{d: d, mem: mem, out: make([]bool, len(sizes)), last: -1}
	at := head * len(sizes)
	for i, n := range sizes {
		u := (*urb)(unsafe.Pointer(&mem[head*i]))
		*u = urb{kind: urbBulk, endpoint: endpoint, buffer: unsafe.Pointer(&mem[at]), length: int32(n)}
		q.urbs = append(q.urbs, u)
		q.data = append(q.data, mem[at:at+n])
		at += n
	}
	for i := range q.urbs {
		if err := q.submit(i); err != nil {
			q.Close()
			return nil, err
		}
	}
	return q, nil
}

func (q *Queue) submit(i int) error {
	if err := q.d.ioctl(ioSubmit, unsafe.Pointer(q.urbs[i])); err != nil {
		return fmt.Errorf("queue a read: %w", err)
	}
	q.out[i] = true
	return nil
}

// reap takes back one finished read and returns false if there is none.
func (q *Queue) reap(request uint) (bool, error) {
	var done *urb
	if err := q.d.ioctl(request, unsafe.Pointer(&done)); err != nil {
		if errors.Is(err, unix.EAGAIN) {
			return false, nil
		}
		return false, err
	}
	for i, u := range q.urbs {
		if u == done {
			q.out[i] = false
		}
	}
	return true, nil
}

// Next waits for the oldest read. What it returns stays valid until Again or
// Close.
func (q *Queue) Next(ctx context.Context, timeout time.Duration) ([]byte, error) {
	i := q.next
	deadline := time.Now().Add(timeout)
	for q.out[i] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil, ErrTimeout
		}
		// The file becomes "writable" when a read has finished. Short waits,
		// so that a cancelled context is noticed.
		p := []unix.PollFd{{Fd: int32(q.d.fd), Events: unix.POLLOUT}}
		if _, err := unix.Poll(p, int(min(left, 50*time.Millisecond).Milliseconds())+1); err != nil && !errors.Is(err, unix.EINTR) {
			return nil, err
		}
		if p[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 && p[0].Revents&unix.POLLOUT == 0 {
			return nil, ErrGone
		}
		for {
			more, err := q.reap(ioReapNow)
			if err != nil {
				return nil, err
			}
			if !more {
				break
			}
		}
	}
	q.last, q.next = i, (i+1)%len(q.urbs)
	u := q.urbs[i]
	switch e := unix.Errno(-u.status); e {
	case 0:
		return q.data[i][:u.actual], nil
	case unix.ENODEV, unix.ESHUTDOWN, unix.ENOENT, unix.ECONNRESET:
		return nil, ErrGone
	default:
		return nil, fmt.Errorf("read from the device: %w", e)
	}
}

// Again queues the read that Next returned last once more.
func (q *Queue) Again() error { return q.submit(q.last) }

// Close cancels what still waits.
func (q *Queue) Close() {
	for i, u := range q.urbs {
		if q.out[i] {
			// An error means it has just finished; it is reaped all the same.
			_ = q.d.ioctl(ioDiscard, unsafe.Pointer(u))
		}
	}
	for i := range q.urbs {
		for q.out[i] {
			if _, err := q.reap(ioReap); err != nil {
				return // unplugged: the kernel may still own the memory, so leave it
			}
		}
	}
	_ = unix.Munmap(q.mem)
}

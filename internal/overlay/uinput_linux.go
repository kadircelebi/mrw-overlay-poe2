//go:build linux

package overlay

import (
	"encoding/binary"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	uiDevCreate  = 0x5501
	uiDevDestroy = 0x5502
	uiDevSetup   = 0x405c5503
	uiAbsSetup   = 0x401c5504
	uiSetEvBit   = 0x40045564
	uiSetKeyBit  = 0x40045565
	uiSetAbsBit  = 0x40045567
	uiSetPropBit = 0x4004556e

	evSyn = 0x00
	evKey = 0x01
	evAbs = 0x03

	absX = 0x00
	absY = 0x01

	btnLeft         = 0x110
	inputPropDirect = 0x01

	synReport = 0x00

	keyEsc      = 1
	keyEnter    = 28
	keyLeftCtrl = 29
	keyA        = 30
	keyLeftShft = 42
	keyC        = 46
	keyV        = 47
	keyLeftAlt  = 56

	busUSB = 0x03
)

type uinputInputID struct {
	BusType uint16
	Vendor  uint16
	Product uint16
	Version uint16
}

type uinputSetup struct {
	ID           uinputInputID
	Name         [80]byte
	FFEffectsMax uint32
}

type uinputAbsSetup struct {
	Code       uint16
	Pad        uint16
	Value      int32
	Minimum    int32
	Maximum    int32
	Fuzz       int32
	Flat       int32
	Resolution int32
}

type linuxInputEvent struct {
	Sec   int64
	Usec  int64
	Type  uint16
	Code  uint16
	Value int32
}

func encodeInputEvent(typ, code uint16, value int32) [24]byte {
	var b [24]byte
	// Time fields are left zero; the kernel fills them on write.
	binary.LittleEndian.PutUint16(b[16:18], typ)
	binary.LittleEndian.PutUint16(b[18:20], code)
	binary.LittleEndian.PutUint32(b[20:24], uint32(value))
	return b
}

func buildUinputSetup(name string) uinputSetup {
	var s uinputSetup
	s.ID = uinputInputID{
		BusType: busUSB,
		Vendor:  0x1234,
		Product: 0x5678,
		Version: 1,
	}
	copy(s.Name[:79], name)
	return s
}

// openUinput keeps the device out of the programs the app starts: a browser
// opened from it would otherwise hold the virtual keyboard too.
func openUinput(path string) (int, error) {
	return unix.Open(path, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
}

type uinputKeyboard struct {
	mu  sync.Mutex
	fd  int
	err error
}

var (
	uinputOnce sync.Once
	uinputKbd  = &uinputKeyboard{fd: -1}
)

func getUinputKeyboard() (*uinputKeyboard, error) {
	uinputOnce.Do(func() {
		uinputKbd.init()
	})
	if uinputKbd.err != nil {
		return nil, uinputKbd.err
	}
	return uinputKbd, nil
}

func (k *uinputKeyboard) init() {
	fd, err := openUinput("/dev/uinput")
	if err != nil {
		k.err = fmt.Errorf("open /dev/uinput: %w", err)
		return
	}
	fail := func(step string, e error) {
		_ = unix.Close(fd)
		k.err = fmt.Errorf("%s: %w", step, e)
	}
	if err := unix.IoctlSetInt(fd, uiSetEvBit, evKey); err != nil {
		fail("UI_SET_EVBIT(EV_KEY)", err)
		return
	}
	if err := unix.IoctlSetInt(fd, uiSetEvBit, evSyn); err != nil {
		fail("UI_SET_EVBIT(EV_SYN)", err)
		return
	}
	for _, code := range []int{keyEsc, keyEnter, keyLeftCtrl, keyA, keyLeftShft, keyC, keyV, keyLeftAlt} {
		if err := unix.IoctlSetInt(fd, uiSetKeyBit, code); err != nil {
			fail("UI_SET_KEYBIT", err)
			return
		}
	}
	setup := buildUinputSetup("MrW-Overlay Virtual Keyboard")
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(uiDevSetup), uintptr(unsafe.Pointer(&setup)))
	if errno != 0 {
		fail("UI_DEV_SETUP", errno)
		return
	}
	if err := unix.IoctlSetInt(fd, uiDevCreate, 0); err != nil {
		// On kernels where UI_DEV_CREATE takes no arg, IoctlSetInt passes 0 which is valid.
		fail("UI_DEV_CREATE", err)
		return
	}
	// Give libinput / the Wayland compositor a moment to register the new device.
	time.Sleep(150 * time.Millisecond)
	k.fd = fd
}

func (k *uinputKeyboard) emit(events ...[24]byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fd < 0 {
		return os.ErrClosed
	}
	buf := make([]byte, 0, len(events)*24)
	for _, ev := range events {
		buf = append(buf, ev[:]...)
	}
	_, err := unix.Write(k.fd, buf)
	return err
}

func (k *uinputKeyboard) sendKey(code uint16, down bool) error {
	val := int32(0)
	if down {
		val = 1
	}
	return k.emit(
		encodeInputEvent(evKey, code, val),
		encodeInputEvent(evSyn, synReport, 0),
	)
}

type uinputPointer struct {
	mu   sync.Mutex
	fd   int
	maxW int32
	maxH int32
	err  error
}

var (
	uinputPtrOnce sync.Once
	uinputPtr     = &uinputPointer{fd: -1}
)

func getUinputPointer(screenW, screenH int) (*uinputPointer, error) {
	if screenW <= 0 || screenH <= 0 {
		screenW, screenH = 1920, 1080
	}
	uinputPtrOnce.Do(func() {
		uinputPtr.init(int32(screenW), int32(screenH))
	})
	if uinputPtr.err != nil {
		return nil, uinputPtr.err
	}
	return uinputPtr, nil
}

func (p *uinputPointer) init(w, h int32) {
	fd, err := openUinput("/dev/uinput")
	if err != nil {
		p.err = fmt.Errorf("open /dev/uinput: %w", err)
		return
	}
	fail := func(step string, e error) {
		_ = unix.Close(fd)
		p.err = fmt.Errorf("%s: %w", step, e)
	}
	for _, ev := range []int{evAbs, evKey, evSyn} {
		if err := unix.IoctlSetInt(fd, uiSetEvBit, ev); err != nil {
			fail("UI_SET_EVBIT", err)
			return
		}
	}
	if err := unix.IoctlSetInt(fd, uiSetKeyBit, btnLeft); err != nil {
		fail("UI_SET_KEYBIT(BTN_LEFT)", err)
		return
	}
	if err := unix.IoctlSetInt(fd, uiSetPropBit, inputPropDirect); err != nil {
		fail("UI_SET_PROPBIT(INPUT_PROP_DIRECT)", err)
		return
	}
	for _, axis := range []struct {
		code uint16
		max  int32
	}{{absX, w - 1}, {absY, h - 1}} {
		if err := unix.IoctlSetInt(fd, uiSetAbsBit, int(axis.code)); err != nil {
			fail("UI_SET_ABSBIT", err)
			return
		}
		abs := uinputAbsSetup{Code: axis.code, Minimum: 0, Maximum: axis.max}
		_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(uiAbsSetup), uintptr(unsafe.Pointer(&abs)))
		if errno != 0 {
			fail("UI_ABS_SETUP", errno)
			return
		}
	}
	setup := buildUinputSetup("MrW-Overlay Virtual Pointer")
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(uiDevSetup), uintptr(unsafe.Pointer(&setup)))
	if errno != 0 {
		fail("UI_DEV_SETUP", errno)
		return
	}
	if err := unix.IoctlSetInt(fd, uiDevCreate, 0); err != nil {
		fail("UI_DEV_CREATE", err)
		return
	}
	time.Sleep(150 * time.Millisecond)
	p.fd, p.maxW, p.maxH = fd, w, h
}

func movePointerAbs(x, y, screenW, screenH int) error {
	p, err := getUinputPointer(screenW, screenH)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fd < 0 {
		return os.ErrClosed
	}
	tx := int32(x)
	ty := int32(y)
	if screenW > 0 && p.maxW > 0 && int32(screenW) != p.maxW {
		tx = int32(int64(x) * int64(p.maxW) / int64(screenW))
	}
	if screenH > 0 && p.maxH > 0 && int32(screenH) != p.maxH {
		ty = int32(int64(y) * int64(p.maxH) / int64(screenH))
	}
	tx = max(0, min(tx, p.maxW-1))
	ty = max(0, min(ty, p.maxH-1))

	var buf [72]byte
	evX := encodeInputEvent(evAbs, absX, tx)
	evY := encodeInputEvent(evAbs, absY, ty)
	evS := encodeInputEvent(evSyn, synReport, 0)
	copy(buf[0:24], evX[:])
	copy(buf[24:48], evY[:])
	copy(buf[48:72], evS[:])
	_, err = unix.Write(p.fd, buf[:])
	return err
}

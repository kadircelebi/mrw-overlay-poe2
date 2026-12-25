//go:build linux

package overlay

import (
	"encoding/binary"
	"os"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func TestUinputStructsAndEncoding(t *testing.T) {
	if got := unsafe.Sizeof(linuxInputEvent{}); got != 24 {
		t.Fatalf("sizeof(linuxInputEvent) = %d, want 24", got)
	}
	if got := unsafe.Sizeof(uinputSetup{}); got != 92 {
		t.Fatalf("sizeof(uinputSetup) = %d, want 92", got)
	}
	if got := unsafe.Sizeof(uinputAbsSetup{}); got != 28 {
		t.Fatalf("sizeof(uinputAbsSetup) = %d, want 28", got)
	}

	ev := encodeInputEvent(evKey, keyC, 1)
	if typ := binary.LittleEndian.Uint16(ev[16:18]); typ != evKey {
		t.Fatalf("event type = %d, want %d", typ, evKey)
	}
	if code := binary.LittleEndian.Uint16(ev[18:20]); code != keyC {
		t.Fatalf("event code = %d, want %d", code, keyC)
	}
	if val := int32(binary.LittleEndian.Uint32(ev[20:24])); val != 1 {
		t.Fatalf("event value = %d, want 1", val)
	}

	setup := buildUinputSetup("MrW-Overlay Virtual Keyboard")
	if setup.ID.BusType != busUSB {
		t.Fatalf("setup BusType = %d, want %d", setup.ID.BusType, busUSB)
	}
	if string(setup.Name[:28]) != "MrW-Overlay Virtual Keyboard" {
		t.Fatalf("unexpected setup name: %q", string(setup.Name[:28]))
	}
}

func TestUinputIsNotInheritedByChildPrograms(t *testing.T) {
	fd, err := openUinput(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	if err != nil {
		t.Fatal(err)
	}
	if flags&unix.FD_CLOEXEC == 0 {
		t.Fatal("the device is passed on to child programs")
	}
}

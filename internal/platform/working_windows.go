package platform

import (
	"context"
	"encoding/binary"
	"log"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	taskDialog  = windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect")
	sendMessage = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageW")
)

const (
	dialogMarquee  = 0x0400 // TDF_SHOW_MARQUEE_PROGRESS_BAR
	dialogTimer    = 0x0800 // TDF_CALLBACK_TIMER
	dialogCanLeave = 0x0008 // TDF_ALLOW_DIALOG_CANCELLATION
	cancelButton   = 0x0008 // TDCBF_CANCEL_BUTTON
	idCancel       = 2

	dialogCreated = 0 // TDN_CREATED
	dialogTick    = 4 // TDN_TIMER, about every 200 ms

	setMarquee  = 0x0400 + 107 // TDM_SET_PROGRESS_BAR_MARQUEE
	clickButton = 0x0400 + 102 // TDM_CLICK_BUTTON
)

// working is the job of the dialog on screen; there is one at a time.
var (
	workingMu   sync.Mutex
	workingDone atomic.Bool
	workingProc = sync.OnceValue(func() uintptr {
		return windows.NewCallback(func(hwnd, note, _, _, _ uintptr) uintptr {
			switch note {
			case dialogCreated:
				_, _, _ = sendMessage.Call(hwnd, setMarquee, 1, 0)
			case dialogTick:
				if workingDone.Load() {
					_, _, _ = sendMessage.Call(hwnd, clickButton, idCancel, 0)
				}
			}
			return 0
		})
	})
)

// Working does a job behind a small Windows dialog that shows it is going on
// and can be cancelled, and returns once the job has ended. Like Ask it needs
// none of the app's own windows. Without the dialog the job is done all the
// same.
func Working(title, heading, text string, job func(context.Context) error) error {
	workingMu.Lock()
	defer workingMu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	workingDone.Store(false)
	result := make(chan error, 1)
	go func() {
		err := job(ctx)
		result <- err
		workingDone.Store(true)
	}()
	if err := showWorking(title, heading, text); err != nil {
		log.Printf("progress dialog: %v", err)
		return <-result
	}
	cancel() // the player closed it, or the job is over
	return <-result
}

// showWorking keeps the dialog up until it is cancelled or the job is done.
func showWorking(title, heading, text string) error {
	if err := taskDialog.Find(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var pin runtime.Pinner
	defer pin.Unpin()
	str := func(s string) uint64 {
		p, err := windows.UTF16PtrFromString(s)
		if err != nil {
			return 0
		}
		pin.Pin(p)
		return uint64(uintptr(unsafe.Pointer(p)))
	}
	// TASKDIALOGCONFIG has no gaps between its fields, unlike a Go struct.
	const size = 160
	config := new([size]byte)
	put32 := func(at int, v uint32) { binary.LittleEndian.PutUint32(config[at:], v) }
	put64 := func(at int, v uint64) { binary.LittleEndian.PutUint64(config[at:], v) }
	put32(0, size)
	put32(20, dialogMarquee|dialogTimer|dialogCanLeave)
	put32(24, cancelButton)
	put64(28, str(title))
	put64(44, str(heading))
	put64(52, str(text))
	put64(140, uint64(workingProc()))
	r, _, _ := taskDialog.Call(uintptr(unsafe.Pointer(config)), 0, 0, 0)
	if r != 0 {
		return windows.Errno(uint32(r))
	}
	return nil
}

// Package macsound hears what the other programs of this Mac play. The system asks
// the user before the first time, and gives silence when they said no.
package macsound

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework CoreAudio -framework Foundation
#include "macsound.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"
)

// Can says whether this Mac lets a program listen. It takes macOS 14.4.
func Can() bool { return bool(C.macsound_can()) }

// Listener is the sound from now on: 32-bit floats of one channel, in the byte order
// of the Mac. It ends when the sound changes its form, as with new headphones.
type Listener struct {
	Rate int // samples in a second

	*os.File
	native unsafe.Pointer
	leave  func() bool
	once   sync.Once
}

// Listen leaves out what Kandoo itself plays. The end of ctx ends the sound, also for
// a Read that waits.
func Listen(ctx context.Context) (*Listener, error) {
	if !Can() {
		return nil, errors.ErrUnsupported
	}
	var (
		out, code C.int
		rate      C.double
		step      *C.char
	)
	native := C.macsound_start(&out, &rate, &step, &code)
	if native == nil {
		return nil, fmt.Errorf("listen to the Mac: %s: code %d", C.GoString(step), int(code))
	}
	l := &Listener{Rate: int(rate), File: os.NewFile(uintptr(out), "the sound of the Mac"), native: native}
	l.leave = context.AfterFunc(ctx, func() { _ = l.SetReadDeadline(time.Now()) }) // it may be closed already
	return l, nil
}

// Close stops listening.
func (l *Listener) Close() (err error) {
	l.once.Do(func() {
		l.leave()
		C.macsound_stop(l.native)
		err = l.File.Close()
	})
	return err
}

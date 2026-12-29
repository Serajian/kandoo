// Package callwin gives a call a window of its own, to put on another screen. Wails
// opens no window for a page that asks for one, and another window of Wails would be
// another page, which cannot show the pictures of this one.
package callwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include "callwin.h"
*/
import "C"

import "unsafe"

// Allow lets the page in window, an NSWindow, open one. It runs on the main thread, once.
func Allow(window unsafe.Pointer) bool { return window != nil && bool(C.callwin_allow(window)) }

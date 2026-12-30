// Package macaccess says what the user lets Kandoo do on this Mac, and asks for the
// rest. The Mac asks once for each thing. After a no only its own settings change it.
package macaccess

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AVFoundation -framework Foundation -framework UserNotifications
#include "macaccess.h"
*/
import "C"

// Kind is something the Mac asks the user about.
type Kind string

const (
	Notifications Kind = "notifications" // only inside of an .app
	Microphone    Kind = "microphone"
	Camera        Kind = "camera"
	Sound         Kind = "sound" // of the other programs
)

// Kinds are all of them, in the order in which to show and ask.
var Kinds = []Kind{Notifications, Microphone, Camera, Sound}

// State is what the user said so far.
type State string

const (
	Unknown State = "" // the Mac does not tell
	Unasked State = "unasked"
	Denied  State = "denied"
	Given   State = "given"
)

var native = map[Kind]C.int{
	Notifications: C.macaccess_notifications, Microphone: C.macaccess_microphone, Camera: C.macaccess_camera, Sound: C.macaccess_sound,
}

// Get asks nobody anything.
func (k Kind) Get() State {
	n, ok := native[k]
	if !ok {
		return Unknown
	}
	return map[C.int]State{C.macaccess_unasked: Unasked, C.macaccess_denied: Denied, C.macaccess_given: Given}[C.macaccess_state(n)]
}

// Ask shows the question of the Mac and waits for the answer, for notifications half a
// minute at most: their question is a banner, which people let go by. When there was one
// already it shows nothing. It must not run on the main thread.
func (k Kind) Ask() {
	if n, ok := native[k]; ok {
		C.macaccess_ask(n)
	}
}

// Settings is the page of the System Settings where the user changes the answer.
func (k Kind) Settings(bundle string) string {
	const privacy = "x-apple.systempreferences:com.apple.preference.security?"
	switch k {
	case Notifications:
		return "x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=" + bundle
	case Microphone:
		return privacy + "Privacy_Microphone"
	case Camera:
		return privacy + "Privacy_Camera"
	case Sound:
		return privacy + "Privacy_AudioCapture"
	}
	return ""
}

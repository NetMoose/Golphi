//go:build windows && amd64

package ui

import (
	"reflect"
	"syscall"

	"github.com/NetMoose/Golphi/internal/backend"
)

// Capture the actual child handles on the UI thread, then send targeted
// messages through the OS queue without taking over the user's keyboard.
func nativeDispatchInput(driver backend.Driver, button, edit backend.Peer) (click, typeX, release func()) {
	peers := reflect.ValueOf(driver).Elem().FieldByName("peers")
	post := syscall.NewLazyDLL("user32.dll").NewProc("PostMessageW")
	send := func(id backend.Peer, msg, wparam uintptr) func() {
		hwnd := peers.MapIndex(reflect.ValueOf(id)).FieldByName("hwnd").Uint()
		require(hwnd != 0)
		return func() {
			ok, _, err := post.Call(uintptr(hwnd), msg, wparam, 0)
			if ok == 0 {
				panic(err)
			}
		}
	}
	const bmClick, wmChar = 0x00F5, 0x0102
	return send(button, bmClick, 0), send(edit, wmChar, 'x'), func() {}
}

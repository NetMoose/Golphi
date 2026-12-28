//go:build windows && amd64

package win32

import "github.com/NetMoose/Golphi/internal/backend"

func (d *driver) SetInputEnabled(id backend.Peer, enabled bool) error {
	hwnd, err := d.formWindow(id)
	if err != nil {
		return err
	}
	var value uintptr
	if enabled {
		value = 1
	}
	// EnableWindow returns the previous disabled state, not a success flag.
	d.api["EnableWindow"].Call(hwnd, value)
	return nil
}

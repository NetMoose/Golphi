//go:build linux && amd64

package gtk4

import "github.com/NetMoose/Golphi/internal/backend"

func (d *driver) SetInputEnabled(id backend.Peer, enabled bool) error {
	p, err := d.lookupWindow(id)
	if err != nil {
		return err
	}
	var sensitive int32
	if enabled {
		sensitive = 1
	}
	d.api.sensitive(p.handle, sensitive)
	return nil
}

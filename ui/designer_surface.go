package ui

import (
	"errors"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/designersurface"
	"github.com/NetMoose/Golphi/internal/uithread"
)

func init() {
	designersurface.RegisterPanelBinder(func(host any, surface *designersurface.Surface) error {
		p, ok := host.(*Panel)
		if !ok || p == nil || !uithread.IsUI() || runActive.Load() || runUsed.Load() {
			return errors.New("ui: designer surface requires a panel before Run on the UI thread")
		}
		if p.Destroyed() || p.canvas != nil {
			return errors.New("ui: designer surface requires a live, unused panel")
		}
		if _, ok := p.parent.(*Form); !ok || len(p.children) != 0 {
			return errors.New("ui: designer panel must be an empty child of the form")
		}
		p.canvas = surface
		return nil
	})
}

func (r *application) attachDesignerSurface(c *component, p backend.Peer) error {
	if _, ok := c.parent.(*Form); !ok || len(c.children) != 0 {
		return errors.New("ui: designer panel must be an empty child of the form")
	}
	d, ok := r.driver.(interface {
		AttachDesignerSurface(backend.Peer, *designersurface.Surface) error
	})
	if !ok {
		return errors.New("ui: designer surface requires the GTK4 backend")
	}
	return d.AttachDesignerSurface(p, c.canvas)
}

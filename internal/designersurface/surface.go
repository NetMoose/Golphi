// Package designersurface is the private bridge between the Golphi designer,
// the UI package and the native drawing area.
package designersurface

import (
	"errors"

	"github.com/NetMoose/Golphi/internal/uithread"
)

type Rect struct {
	X, Y, Width, Height int
}

type Box struct {
	Rect
	Label    string
	Selected bool
	Clip     *Rect
}

// Surface callbacks run on the UI thread. Scene only reads the model; the
// gesture callbacks can change it. All pointer coordinates are surface-local.
type Surface struct {
	Scene                        func(width, height int) []Box
	DragStart, DragMove, DragEnd func(x, y int)
	bound                        bool
	redraw                       func()
}

var bindPanel func(any, *Surface) error

// RegisterPanelBinder installs the UI-side bridge during package initialization.
func RegisterPanelBinder(bind func(any, *Surface) error) { bindPanel = bind }

// Attach reserves a UI Panel before Form.Run. The panel remains at its
// original position in the designer shell.
func Attach(panel any, s *Surface) error {
	if !uithread.IsUI() {
		return errors.New("designer: surface attachment requires the UI thread")
	}
	if bindPanel == nil || s == nil || s.Scene == nil || s.bound {
		return errors.New("designer: surface requires a scene and may be attached once")
	}
	if err := bindPanel(panel, s); err != nil {
		return err
	}
	s.bound = true
	return nil
}

// SetRedraw is called by the native backend when the surface is bound or released.
func (s *Surface) SetRedraw(redraw func()) { s.redraw = redraw }

// Redraw schedules a draw on the UI thread. No redraw is needed before Run.
func (s *Surface) Redraw() {
	if !uithread.IsUI() {
		panic("designer: redraw requires the UI thread")
	}
	if s.redraw != nil {
		s.redraw()
	}
}

//go:build linux && amd64

package ui

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func init() {
	extraScenarios["visibility-layout"] = func() { visibilityLayoutScenario(0) }
	extraScenarios["visibility-constrained"] = func() { visibilityLayoutScenario(500) }
}

func TestNativeVisibilityLayout(t *testing.T) {
	runExtendedControlsScenario(t, "visibility-layout")
	runExtendedControlsScenario(t, "visibility-constrained")
}

type failingShowObserver struct {
	visibilityObserver
	reject bool
}

var errAfterShow = errors.New("injected failure after GTK show")

// Fail after changing the real widget, so both visibility and the previously
// applied native geometry must be restored by the same transaction.
func (d *failingShowObserver) SetControlVisible(id backend.Peer, visible bool) (func() error, error) {
	undo, err := d.visibilityObserver.SetControlVisible(id, visible)
	if err != nil || !visible || !d.reject {
		return undo, err
	}
	d.reject = false
	return func() error {
		_, err := d.visibilityObserver.SetControlVisible(id, false)
		return err
	}, errAfterShow
}

func visibilityLayoutScenario(maxWidth int) {
	want := 600
	if maxWidth != 0 {
		want = maxWidth
	}
	f := NewForm()
	f.SetClientSize(1250, 180)
	parent, p := NewPanel(f), NewPanel(f)
	bar := NewButton(f)
	require(parent.SetBounds(0, 0, 800, 100) == nil && parent.SetParent(f) == nil)
	require(p.SetBounds(0, 0, 200, 100) == nil && p.SetAnchors(AnchorLeft|AnchorRight) == nil && p.SetParent(parent) == nil)
	require(bar.SetBounds(0, 0, 200, 100) == nil && bar.SetAnchors(AnchorLeft|AnchorRight) == nil && bar.SetParent(p) == nil)
	require(p.SetConstraints(Constraints{MaxWidth: maxWidth}) == nil)
	d := &alignedObserver{}
	d.nativeObserver = nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}
	newDriver = func() backend.Driver { return d }
	var widths []int
	p.SetOnResize(func() { w, _ := p.ClientSize(); widths = append(widths, w) })
	d.start = func() {
		r := f.runtime.(*application)
		window, widget := d.handle(r, &f.component), d.handle(r, &p.component)
		lib := d.library()
		var width func(uintptr) int32
		purego.RegisterLibFunc(&width, lib, "gtk_widget_get_width")
		probe := newStackProbeWithCSS(lib, `window > overlay {background: white;} button {background: #ff00ff; border: 0; border-radius: 0; outline: none; box-shadow: none; transition: none;}`)
		x := openExtendedControlInput()
		type frame struct {
			width                int32
			first, last, outside uint32
		}
		painted := make(chan frame, 1)
		watch := func() {
			afterVisibilityPaint(lib, window, func() {
				pixel := func(col int32) uint32 { return probe.pixelAt(x.display, col, 50) }
				painted <- frame{width(widget), pixel(50), pixel(int32(want - 1)), pixel(int32(want))}
			})
		}
		watch()
		go func() {
			defer x.close()
			call := func(fn func()) {
				done := make(chan struct{})
				require(Post(func() { fn(); close(done) }) == nil)
				<-done
			}
			initial := <-painted
			require(initial.width == 200 && initial.first == 0xff00ff)
			call(func() {
				require(slices.Equal(widths, []int{200}))
				require(p.SetVisible(false) == nil)
				for _, w := range []int{900, 1200} {
					require(parent.SetBounds(0, 0, w, 100) == nil && p.bounds.Width == 200 && bar.bounds.Width == 200)
				}
				d.reject = true
				require(errors.Is(p.SetVisible(true), errAfterShow))
				require(!p.Visible() && p.bounds.Width == 200 && bar.bounds.Width == 200 && p.pendingResize == nil)
				watch()
			})
			hidden := <-painted
			require(hidden.first == 0xffffff && hidden.last == 0xffffff)
			call(func() {
				require(slices.Equal(widths, []int{200}) && p.SetVisible(true) == nil)
				require(p.Visible() && p.bounds.Width == want && bar.bounds.Width == want)
				watch()
			})
			shown := <-painted
			fmt.Printf("initial width %d, after failed show #%06x, first visible frame width %d, last #%06x outside #%06x\n", initial.width, hidden.first, shown.width, shown.last, shown.outside)
			require(shown == (frame{int32(want), 0xff00ff, 0xff00ff, 0xffffff}))
			call(func() {
				fmt.Printf("OnResize widths %v\n", widths)
				require(slices.Equal(widths, []int{200, want}))
				f.Destroy()
			})
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}

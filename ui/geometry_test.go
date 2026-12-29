package ui

import (
	"fmt"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func geometryPanic(t *testing.T, call func()) any {
	t.Helper()
	var result any
	func() { defer func() { result = recover() }(); call() }()
	if result == nil {
		t.Fatal("geometry operation did not panic")
	}
	return result
}

func TestGeometryPreservesLogicalCoordinates(t *testing.T) {
	owner := NewForm()
	parent := owner
	parent.SetClientSize(501, 303)
	controls := []*control{&NewEdit(owner).control, &NewButton(owner).control, &NewLabel(owner).control}
	for _, c := range controls {
		if err := c.SetParent(parent); err != nil {
			t.Fatal(err)
		}
		// Extending beyond the client area is valid; no automatic clipping/layout.
		c.SetBounds(490, 0, 99, 27)
		if c.bounds != (backend.Bounds{X: 490, Y: 0, Width: 99, Height: 27}) {
			t.Fatalf("changed logical bounds: %+v", c.bounds)
		}
	}
	if parent.bounds != (backend.Bounds{Width: 501, Height: 303}) {
		t.Fatalf("changed client size: %+v", parent.bounds)
	}
}

func TestGeometryRejectsInvalidValuesWithoutMutation(t *testing.T) {
	f := NewForm()
	f.SetClientSize(400, 300)
	for _, size := range [][2]int{{0, 1}, {-1, 1}, {1, 0}, {1, -1}} {
		before := f.bounds
		geometryPanic(t, func() { f.SetClientSize(size[0], size[1]) })
		if f.bounds != before {
			t.Fatal("invalid client size mutated form")
		}
	}
	c := NewEdit(f)
	c.SetBounds(4, 5, 60, 20)
	for _, b := range [][4]int{{-1, 0, 1, 1}, {0, -1, 1, 1}, {0, 0, 0, 1}, {0, 0, -1, 1}, {0, 0, 1, 0}, {0, 0, 1, -1}} {
		before := c.bounds
		geometryPanic(t, func() { c.SetBounds(b[0], b[1], b[2], b[3]) })
		if c.bounds != before {
			t.Fatal("invalid bounds mutated control")
		}
	}
}

func TestWindowConfigurationFrozenWhenRunStarts(t *testing.T) {
	f := NewForm()
	f.SetClientSize(400, 300)
	f.started = true
	before := f.bounds
	geometryPanic(t, func() { f.SetResizable(true) })
	geometryPanic(t, func() { f.SetMinClientSize(40, 40) })
	geometryPanic(t, func() { f.SetClientSize(500, 400) })
	if f.bounds != before {
		t.Fatal("started client size mutated")
	}
}

func TestGeometryDestroyedCheckPrecedesOtherValidation(t *testing.T) {
	f := NewForm()
	c := NewLabel(f)
	f.started, c.started = true, true
	f.Destroy()
	for _, call := range []func(){func() { f.ClientSize() }, func() { c.Bounds() }, func() { c.Anchors() }, func() { c.SetAnchors(0) }, func() { f.SetClientSize(0, 0) }, func() { c.SetBounds(-1, -1, 0, 0) }} {
		if got := fmt.Sprint(geometryPanic(t, call)); got != "ui: operation on destroyed component" {
			t.Fatalf("wrong first validation: %s", got)
		}
	}
}

func TestLayoutDefaultsAndValidation(t *testing.T) {
	f := NewForm()
	b := NewButton(f)
	if w, h := f.ClientSize(); w != 400 || h != 180 || b.Anchors() != AnchorLeft|AnchorTop {
		t.Fatal(w, h, b.Anchors())
	}
	if x, y, w, h := b.Bounds(); x != 0 || y != 0 || w != 120 || h != 28 {
		t.Fatal(x, y, w, h)
	}
	geometryPanic(t, func() { b.SetAnchors(16) })
	geometryPanic(t, func() { f.SetMinClientSize(0, 20) })
	geometryPanic(t, func() { f.SetMinClientSize(401, 20) })
	f.SetMinClientSize(200, 100)
	geometryPanic(t, func() { f.SetClientSize(190, 150) })
	if b.Anchors() != AnchorLeft|AnchorTop {
		t.Fatal(b.Anchors())
	}
}

func TestContainerSize(t *testing.T) {
	f := NewForm()
	p := NewPanel(f)
	f.SetClientSize(250, 300)
	if p.SetBounds(0, 0, 400, 300) != nil || p.SetParent(f) != nil {
		t.Fatal("panel setup")
	}
	for c, want := range map[Container]int{f: 250, p: 400} {
		if w, h := c.ClientSize(); w != want || h != 300 {
			t.Fatalf("%T size %dx%d", c, w, h)
		}
	}
	f.Destroy()
	for _, c := range []Container{f, p} {
		geometryPanic(t, func() { c.ClientSize() })
		geometryPanic(t, func() { c.SetOnResize(nil) })
		geometryPanic(t, func() { c.Controls() })
		geometryPanic(t, func() { c.ControlCount() })
		geometryPanic(t, func() { c.Control(0) })
	}
}

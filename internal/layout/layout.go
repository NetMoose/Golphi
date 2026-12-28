// Package layout resolves logical rectangles for the runtime and designer.
package layout

import "github.com/NetMoose/Golphi/internal/backend"

type Anchors uint8

const (
	Left Anchors = 1 << iota
	Top
	Right
	Bottom
)

// Resolve always uses the original parent size, even after clamping a child.
// A negative computed position is valid: clipping belongs to the container.
func Resolve(base backend.Bounds, parentWidth, parentHeight, width, height int, anchors Anchors) backend.Bounds {
	base.X, base.Width = axis(base.X, base.Width, width-parentWidth, anchors&Left != 0, anchors&Right != 0)
	base.Y, base.Height = axis(base.Y, base.Height, height-parentHeight, anchors&Top != 0, anchors&Bottom != 0)
	return base
}

func axis(position, size, delta int, near, far bool) (int, int) {
	if !far {
		return position, size
	}
	if near {
		return position, max(1, size+delta)
	}
	return position + delta, size
}

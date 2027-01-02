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
	return ResolveContent(base, backend.Bounds{Width: parentWidth, Height: parentHeight},
		backend.Bounds{Width: width, Height: height}, anchors)
}

// ResolveContent preserves signed distances to the anchored content edges.
// Positions on unanchored axes stay in client coordinates.
func ResolveContent(base, oldContent, content backend.Bounds, anchors Anchors) backend.Bounds {
	base.X, base.Width = axis(base.X, base.Width, content.X-oldContent.X, content.Width-oldContent.Width, anchors&Left != 0, anchors&Right != 0)
	base.Y, base.Height = axis(base.Y, base.Height, content.Y-oldContent.Y, content.Height-oldContent.Height, anchors&Top != 0, anchors&Bottom != 0)
	return base
}

func axis(position, size, offset, delta int, near, far bool) (int, int) {
	if near {
		position += offset
		if far {
			size = max(1, size+delta)
		}
	} else if far {
		position += offset + delta
	}
	return position, size
}

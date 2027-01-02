package layout

import "github.com/NetMoose/Golphi/internal/backend"

type Align uint8

const (
	AlignNone Align = iota
	AlignTop
	AlignBottom
	AlignLeft
	AlignRight
	AlignClient
)

type Insets struct{ Left, Top, Right, Bottom int }

func (i Insets) Valid() bool {
	return i.Left >= 0 && i.Top >= 0 && i.Right >= 0 && i.Bottom >= 0
}

// Content returns the padded client before any strips are taken.
func Content(width, height int, padding Insets) backend.Bounds {
	return backend.Bounds{
		X: padding.Left, Y: padding.Top,
		Width:  max(0, max(0, width-padding.Left)-padding.Right),
		Height: max(0, max(0, height-padding.Top)-padding.Bottom),
	}
}

// Strip places an aligned child in parent coordinates, before ancestor clipping.
// Edge strips consume their margins even when the requested thickness won't fit.
// All clients share the same remainder.
func Strip(remaining backend.Bounds, align Align, width, height int, margins Insets) (bounds, clip, rest backend.Bounds) {
	return Constraints{}.Strip(remaining, align, width, height, margins)
}

func (c Constraints) Strip(remaining backend.Bounds, align Align, width, height int, margins Insets) (bounds, clip, rest backend.Bounds) {
	area := Content(remaining.Width, remaining.Height, margins)
	area.X += remaining.X
	area.Y += remaining.Y
	rest = remaining
	switch align {
	case AlignLeft, AlignRight:
		bounds.Y, bounds.Height = c.vertical().fit(area.Y, area.Height)
		bounds.Width = c.horizontal().clamp(width)
		rest.Width = max(0, area.Width-bounds.Width)
		if align == AlignLeft {
			bounds.X = area.X
			rest.X += remaining.Width - rest.Width
		} else {
			bounds.X = remaining.X + remaining.Width - margins.Right - bounds.Width
		}
	case AlignTop, AlignBottom:
		bounds.X, bounds.Width = c.horizontal().fit(area.X, area.Width)
		bounds.Height = c.vertical().clamp(height)
		rest.Height = max(0, area.Height-bounds.Height)
		if align == AlignTop {
			bounds.Y = area.Y
			rest.Y += remaining.Height - rest.Height
		} else {
			bounds.Y = remaining.Y + remaining.Height - margins.Bottom - bounds.Height
		}
	case AlignClient:
		bounds.X, bounds.Width = c.horizontal().fit(area.X, area.Width)
		bounds.Y, bounds.Height = c.vertical().fit(area.Y, area.Height)
	default:
		panic("layout: Strip requires an edge or client alignment")
	}
	// On each axis one interval contains the other, even for an empty allocation.
	clip.X, clip.Y = max(area.X, bounds.X), max(area.Y, bounds.Y)
	clip.Width, clip.Height = min(area.Width, bounds.Width), min(area.Height, bounds.Height)
	return
}

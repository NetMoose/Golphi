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
	clip = Content(remaining.Width, remaining.Height, margins)
	clip.X += remaining.X
	clip.Y += remaining.Y
	rest = remaining
	bounds = clip
	switch align {
	case AlignLeft, AlignRight:
		bounds.Width = width
		rest.Width = max(0, clip.Width-width)
		clip.Width -= rest.Width
		if align == AlignLeft {
			rest.X += remaining.Width - rest.Width
		} else {
			clip.X += rest.Width
			bounds.X = remaining.X + remaining.Width - margins.Right - width
		}
	case AlignTop, AlignBottom:
		bounds.Height = height
		rest.Height = max(0, clip.Height-height)
		clip.Height -= rest.Height
		if align == AlignTop {
			rest.Y += remaining.Height - rest.Height
		} else {
			clip.Y += rest.Height
			bounds.Y = remaining.Y + remaining.Height - margins.Bottom - height
		}
	case AlignClient:
	default:
		panic("layout: Strip requires an edge or client alignment")
	}
	bounds.Width = max(1, bounds.Width)
	bounds.Height = max(1, bounds.Height)
	return
}

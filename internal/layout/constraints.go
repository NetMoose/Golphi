package layout

// Limits applies to logical dimensions without margins. Zero means unset.
type Limits struct{ MinWidth, MinHeight, MaxWidth, MaxHeight int }

type Justify uint8

const (
	JustifyStart Justify = iota
	JustifyCenter
	JustifyEnd
)

type Constraints struct {
	Limits
	Horizontal, Vertical Justify
}

type axisLimits struct {
	minimum, maximum int
	justify          Justify
}

func (c Constraints) horizontal() axisLimits {
	return axisLimits{c.MinWidth, c.MaxWidth, c.Horizontal}
}

func (c Constraints) vertical() axisLimits {
	return axisLimits{c.MinHeight, c.MaxHeight, c.Vertical}
}

func (a axisLimits) clamp(size int) int {
	if a.maximum > 0 {
		size = min(size, a.maximum)
	}
	return max(1, a.minimum, size)
}

// fit keeps the signed span even when the desired anchor edges cross.
func (a axisLimits) fit(start, span int) (int, int) {
	size := a.clamp(span)
	switch a.justify {
	case JustifyCenter:
		start += (span - size) >> 1 // Arithmetic shift rounds negative odd differences down.
	case JustifyEnd:
		start += span - size
	}
	return start, size
}

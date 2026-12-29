//go:build linux && amd64

package gtk4

import (
	"image"
	"math"
	"slices"
	"testing"
)

// Keep the original double even when it falls between two float32 values.
func fractionSamples(e, f, eps float64, transition ...float64) []float64 {
	points := []float64{e - 1, e + 1, e - .5, e + .5, e - eps, e + eps, e - eps/2, e + eps/2}
	limits := append([]float64{e, f}, transition...)
	for i, v := range limits {
		r := float32(v)
		points = append(points, v, math.Nextafter(v, math.Inf(-1)), math.Nextafter(v, math.Inf(1)),
			float64(r), float64(math.Nextafter32(r, float32(math.Inf(-1)))), float64(math.Nextafter32(r, float32(math.Inf(1)))))
		for _, other := range limits[:i] {
			points = append(points, (v+other)/2)
		}
	}
	slices.Sort(points)
	return slices.Compact(points)
}

// Bracket a single change of recipient down to consecutive double queries.
func fractionTransition(lo, hi float64, hit func(float64) bool) []float64 {
	left := hit(lo)
	if left == hit(hi) {
		return nil
	}
	for math.Nextafter(lo, hi) != hi {
		mid := lo + (hi-lo)/2
		if hit(mid) == left {
			lo = mid
		} else {
			hi = mid
		}
	}
	return []float64{lo, hi}
}

func (p *clipProbe) fractionPick(eps float64, buttons []uintptr, clips []image.Rectangle, edges [][4]float64) int {
	// Widget ancestry is stable for the duration of this synchronous scan.
	names := []string{"background", "button1", "button2", "wrapper"}
	owners := map[uintptr]int{0: 0, p.root: 0, p.client: 0}
	pick := func(x, y float64) int {
		w := p.target(p.client, x, y, 0)
		if owner, ok := owners[w]; ok {
			return owner
		}
		owner := 3
		for i, b := range buttons {
			if p.d.descendant(w, b) {
				owner = i + 1
				break
			}
		}
		owners[w] = owner
		return owner
	}
	total, misses := 0, 0
	check := func(x, y float64) {
		total++
		want := 0
		for i, c := range clips {
			if x >= float64(c.Min.X) && x < float64(c.Max.X) && y >= float64(c.Min.Y) && y < float64(c.Max.Y) {
				want = i + 1
			}
		}
		got := pick(x, y)
		if got != want {
			misses++
			if misses <= 2 {
				p.t.Logf("pick (%g,%g) want=%s got=%s", x, y, names[want], names[got])
			}
		}
	}
	for i, c := range clips {
		original := [4]float64{float64(c.Min.X), float64(c.Min.Y), float64(c.Max.X), float64(c.Max.Y)}
		cx, cy := (original[0]+original[2])/2, (original[1]+original[3])/2
		var grid [4][]float64
		for side, e := range original {
			at := func(v float64) int {
				if side%2 == 0 {
					return pick(v, cy)
				}
				return pick(cx, v)
			}
			f := edges[i][side]
			var transition []float64
			if !c.Empty() {
				radius := min(1., (original[side%2+2]-original[side%2])/2)
				transition = fractionTransition(e-radius, e+radius, func(v float64) bool { return at(v) == i+1 })
			}
			grid[side] = fractionSamples(e, f, eps, transition...)
			before := misses
			rounded := 0
			for j, v := range grid[side] {
				if j > 0 && float32(v) == float32(grid[side][j-1]) {
					rounded++
				}
				if side%2 == 0 {
					check(v, cy)
				} else {
					check(cx, v)
				}
			}
			if len(buttons) == 1 {
				p.t.Logf("pick %c E=%g F=%g transition=%v E[-ulp64,0,+ulp64]=%d/%d/%d float32-collisions=%d/%d misses=%d",
					"LTRB"[side], e, f, transition, at(math.Nextafter(e, e-1)), at(e), at(math.Nextafter(e, e+1)), rounded, len(grid[side]), misses-before)
			}
		}
		for _, xs := range [][]float64{grid[0], grid[2]} {
			for _, ys := range [][]float64{grid[1], grid[3]} {
				for _, x := range xs {
					for _, y := range ys {
						check(x, y)
					}
				}
			}
		}
	}
	p.t.Logf("pick mismatches=%d/%d", misses, total)
	return misses
}

func TestFractionSamples(t *testing.T) {
	const e, f = 500., 499.998
	tr := fractionTransition(e-1, e+1, func(x float64) bool { return x <= f })
	if !slices.Equal(tr, []float64{f, math.Nextafter(f, e)}) {
		t.Fatalf("transition %v", tr)
	}
	grid := fractionSamples(e, f, .01, tr...)
	for _, x := range []float64{499, 499.995, 499.999, 500, 501, math.Nextafter(e, f), float64(math.Nextafter32(e, f))} {
		if !slices.Contains(grid, x) {
			t.Errorf("missing %g in %v", x, grid)
		}
	}
}

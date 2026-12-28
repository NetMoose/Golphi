package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestGeometryTransactions(t *testing.T) {
	for _, mode := range []string{"moves", "rollback", "fatal", "native", "abort", "unsupported", "fixed"} {
		t.Run(mode, func(t *testing.T) { runGraphScenario(t, "geometry-"+mode) })
	}
}

type geometryFake struct {
	treeFake
	mode      string
	mutations int
}

var errMutate = errors.New("failed after write")
var errRestore = errors.New("failed to restore")

func (d *geometryFake) SetBounds(peer backend.Peer, b backend.Bounds) error {
	if err := d.runFake.SetBounds(peer, b); err != nil {
		return err
	}
	d.mutations++
	if d.mutations == 2 {
		switch d.mode {
		case "rollback", "fatal", "native":
			return errMutate
		case "abort":
			d.cb.Failure(&backend.Panic{Value: "geometry aborted"})
		}
	}
	if d.mutations == 3 && d.mode == "fatal" {
		return errRestore
	}
	return nil
}

func init() {
	for _, mode := range []string{"moves", "rollback", "fatal", "native", "abort", "unsupported", "fixed"} {
		extraScenarios["geometry-"+mode] = func() {
			d := &geometryFake{mode: mode}
			d.live = make(map[backend.Peer]bool)
			newDriver = func() backend.Driver {
				if mode == "unsupported" || mode == "fixed" {
					return struct{ backend.Driver }{d}
				}
				return d
			}
			f := NewForm()
			f.SetResizable(mode != "fixed")
			p, q := NewPanel(f), NewPanel(f)
			e := NewEdit(f)
			require(p.SetParent(f) == nil && q.SetParent(f) == nil && e.SetParent(p) == nil)
			require(e.SetBounds(10, 10, 30, 30) == nil && e.SetAnchors(AnchorLeft|AnchorRight) == nil)
			require(p.SetAnchors(AnchorLeft|AnchorRight) == nil && p.SetBounds(0, 0, 200, 100) == nil)
			require(q.SetBounds(0, 0, 400, 200) == nil)
			f.SetClientSize(900, 600)
			if mode != "fixed" {
				f.SetMinClientSize(640, 420)
			}
			d.loop = func() {
				r := f.runtime.(*application)
				resize := func(w int) {
					d.cb.Event(backend.Event{Kind: backend.ClientResize, Peer: 1, Bounds: backend.Bounds{Width: w, Height: 600}})
				}
				before, child := p.placement, e.placement
				if mode == "fixed" {
					require(p.SetBounds(0, 0, 100, 100) != nil && p.SetAnchors(0) != nil && before == p.placement)
					resize(650)
					require(f.bounds.Width == 900)
					return
				}
				require(d.configs[0].Resizable && d.configs[0].MinClientSize.Width == 640)
				if mode == "moves" {
					resize(850)
					require(p.bounds.Width == 150 && e.bounds.Width == 1)
					require(p.SetParent(f) == nil && p.placement == before)
					d.fail = true
					require(p.SetParent(q) != nil && p.Parent() == f && p.placement == before)
					d.fail = false
					require(p.SetParent(q) == nil && p.bounds.Width == 150 && e.placement == child)
					require(q.SetBounds(0, 0, 450, 200) == nil && p.bounds.Width == 200 && e.bounds.Width == 30)
					require(p.SetParent(nil) == nil && p.SetParent(f) == nil && e.placement == child)
					resize(900)
					require(p.bounds.Width == 250 && e.bounds.Width == 80)
					require(e.SetAnchors(AnchorRight) == nil && e.bounds.X == 10)
					require(p.SetBounds(0, 0, 300, 100) == nil && e.bounds.X == 60 && e.bounds.Width == 80)
					resize(910)
					require(p.bounds.Width == 310 && e.bounds.X == 70)
					return
				}
				p.SetOnResize(func() { panic("failed transaction published") })
				if mode == "native" {
					resize(850)
				} else {
					err := p.SetBounds(0, 0, 150, 100)
					require(err != nil)
					if mode != "abort" {
						require(errors.Is(err, errMutate))
					}
				}
				require(before == p.placement && child == e.placement && p.bounds.Width == 200 && e.bounds.Width == 30 && f.bounds.Width == 900)
				if mode == "rollback" {
					require(r.running && d.mutations == 4 && d.configs[1].Bounds == p.bounds && d.configs[2].Bounds == e.bounds)
					require(d.dispatch() == nil)
				} else {
					require(!r.running && p.SetAnchors(0) != nil)
				}
			}
			err := f.Run()
			switch mode {
			case "fatal":
				require(errors.Is(err, errMutate) && errors.Is(err, errRestore))
			case "native":
				require(errors.Is(err, errMutate))
			case "abort":
				require(err != nil && strings.Contains(err.Error(), "geometry aborted"))
			case "unsupported":
				require(err != nil && len(d.configs) == 0)
			default:
				require(err == nil)
			}
		}
	}
}

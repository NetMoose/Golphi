//go:build linux && amd64

package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() { extraScenarios["panel-z-order"] = panelZOrderScenario }

func TestNativePanelZOrder(t *testing.T) {
	runExtendedControlsScenario(t, "panel-z-order")
}

func panelZOrderScenario() {
	f := NewForm()
	f.SetClientSize(320, 200)
	root, a, b := NewPanel(f), NewPanel(f), NewPanel(f)
	require(root.SetBounds(0, 0, 320, 200) == nil && root.SetParent(f) == nil)
	for _, p := range []*Panel{a, b} {
		require(p.SetBounds(10, 10, 300, 180) == nil && p.SetParent(root) == nil)
	}
	edit, other := NewEdit(f), NewEdit(f)
	require(edit.SetBounds(20, 10, 120, 40) == nil && edit.SetParent(a) == nil)
	require(other.SetBounds(150, 10, 90, 40) == nil && other.SetParent(a) == nil)
	top, lower, upper := NewButton(f), NewButton(f), NewButton(f)
	for _, btn := range []*Button{top, lower, upper} {
		require(btn.SetBounds(20, 80, 220, 60) == nil)
	}
	require(top.SetParent(a) == nil && lower.SetParent(b) == nil && upper.SetParent(b) == nil)
	require(a.BringToFront() == nil)

	d := &stackZDriver{nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}}
	newDriver = func() backend.Driver { return d }
	d.start = func() {
		app := f.runtime.(*application)
		probe := newStackProbe(d.library())
		onTop := func(btn *Button) bool {
			require(Component(root.Control(1)) == btn.Parent())
			target := probe.pick(d.handle(app, &f.component), 100, 120, 0)
			for target != 0 && target != d.handle(app, &btn.component) {
				target = probe.parent(target)
			}
			return target != 0
		}
		type identity struct {
			peer       backend.Peer
			generation uint64
			widget     uintptr
		}
		identify := func(c *component) identity {
			id := app.peers[c]
			return identity{id, app.bindingGenerations[id], d.handle(app, c)}
		}
		original := make(map[*component]identity)
		input := func() backend.InputState {
			s, err := d.SnapshotInput(app.peers[&edit.component])
			require(err == nil && s.Focused && s.Text == edit.Text())
			return s
		}
		move := func(text string, reorder func() error) {
			before := input()
			other.SetText(text)
			require(other.pending)
			if err := reorder(); err != nil {
				panic(err)
			}
			require(other.pending && input() == before)
			for c, id := range original {
				require(identify(c) == id)
			}
		}
		var changes []string
		delivered := make(chan string, 4)
		// Queue the change on a sibling so the active GTK insertion remains intact.
		other.SetOnChange(func() {
			input()
			changes = append(changes, other.Text())
			delivered <- other.Text()
		})
		edit.SetOnChange(func() {
			text := edit.Text()
			changes = append(changes, text)
			if text == "x" {
				require(d.callbackDepth > 0)
				if err := lower.BringToFront(); err != nil {
					panic(err)
				}
				require(b.Control(1) == lower)
				require(onTop(top))
				move("handler", a.SendToBack)
				return
			}
			input()
			delivered <- text
		})
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			call := func(fn func()) {
				done := make(chan struct{})
				require(Post(func() { fn(); close(done) }) == nil)
				<-done
			}
			// GTK allocates the new widgets on a later frame.
			waitForTop := func() {
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					var ready bool
					call(func() { ready = onTop(top) })
					if ready {
						return
					}
					time.Sleep(15 * time.Millisecond)
				}
				panic("panel A did not become the native target")
			}
			waitForTop()
			call(func() {
				old := app.peers[&edit.component]
				require(root.SetParent(nil) == nil && root.SetParent(f) == nil)
				require(app.peers[&edit.component] != old)
			})
			waitForTop()
			call(func() {
				for _, p := range []*Panel{root, a, b} {
					p.SetOnResize(func() { panic("unexpected resize during Z-order change") })
				}
				for _, c := range []*component{&a.component, &b.component, &edit.component, &other.component, &top.component, &lower.component, &upper.component} {
					original[c] = identify(c)
				}
			})
			x.click(80, 40)
			x.key("x")
			require(<-delivered == "handler")
			call(func() {
				require(onTop(lower))
				move("post", a.BringToFront)
			})
			require(<-delivered == "post")
			x.key("End")
			x.key("z")
			require(<-delivered == "xz")
			call(func() {
				require(onTop(top))
				require(slices.Equal(changes, []string{"x", "handler", "post", "xz"}))
				fmt.Printf("panel pick A, reattached A, handler B (raised child), Post A, focused Edit x→xz, OnChange %q\n", changes)
				f.Destroy()
			})
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}

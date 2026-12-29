//go:build linux && amd64

package gtk4

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

// Run only in a dedicated Xvfb server. XTEST sends real input to the display.
func TestLayoutClipProbe(t *testing.T) {
	stage := os.Getenv("GOLPHI_CLIP")
	if stage == "" {
		t.Skip("see openspec/changes/archive/2026-12-29-investigate-gtk4-layout-clipping/verification.md")
	}
	switch stage {
	case "control", "basic", "input", "geometry", "stress", "cost", "fraction-control", "B1", "B2", "B3":
	default:
		t.Fatal("unknown probe stage", stage)
	}
	if os.Getenv("GDK_BACKEND") != "x11" {
		t.Fatal("run with GDK_BACKEND=x11 under xvfb-run")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p := &clipProbe{t: t, d: New().(*driver), clicks: make(map[uintptr]int)}
	if err := p.d.Init(backend.Callbacks{}); err != nil {
		t.Fatal(err)
	}
	defer p.d.Close()
	a := p.d.api
	p.win = a.windowNew()
	defer a.windowDestroy(p.win)
	var decorate func(uintptr, int32)
	p.bind(&decorate, "gtk_window_set_decorated")
	decorate(p.win, 0)
	p.client = a.overlayNew()
	p.root = a.fixedNew()
	a.windowChild(p.win, p.client)
	a.overlayAdd(p.client, p.root)
	a.overlayClip(p.client, p.root, 1)
	a.windowSize(p.win, 800, 620)
	cleanup := p.setup()
	defer cleanup()
	a.present(p.win)
	p.pump(120)
	if a.width(p.client) != 800 || a.height(p.client) != 620 {
		t.Fatal("unexpected client size")
	}
	if stage == "fraction-control" || stage == "B1" || stage == "B2" || stage == "B3" {
		p.runFraction(stage)
		return
	}
	p.control()
	if stage == "control" {
		return
	}
	if stage == "cost" {
		p.cost("direct")
	}
	// Continue diagnostics for AH and C despite exact-edge failures.
	kinds := []string{"AH", "C"}
	if stage == "basic" {
		kinds = []string{"A", "AI", "AH", "B", "C"}
	}
	for _, kind := range kinds {
		t.Logf("variant %s", kind)
		p.failed = false
		switch stage {
		case "basic":
			p.basic(kind)
		case "input":
			p.input(kind)
		case "geometry":
			p.geometry(kind)
		case "stress":
			p.stress(kind)
		case "cost":
			p.cost(kind)
		}
		t.Logf("%s %s rejected=%v", kind, stage, p.failed)
	}
}

type clipProbe struct {
	overflow          func(uintptr, int32)
	t                 *testing.T
	d                 *driver
	win, client, root uintptr
	clicks            map[uintptr]int
	pixels            []byte
	stride            int
	failed            bool
	clicked           uintptr
	motion            func(int, int)
	mouse, key        func(int, bool)
	target            func(uintptr, float64, float64, uint32) uintptr
}

func (p *clipProbe) bind(dst any, name string) { purego.RegisterLibFunc(dst, p.d.library, name) }
func (p *clipProbe) setup() func() {
	var cssNew, display func() uintptr
	var cssLoad func(uintptr, string, int64)
	var add func(uintptr, uintptr, uint32)
	var remove func(uintptr, uintptr)
	p.bind(&cssNew, "gtk_css_provider_new")
	p.bind(&display, "gdk_display_get_default")
	p.bind(&cssLoad, "gtk_css_provider_load_from_data")
	p.bind(&add, "gtk_style_context_add_provider_for_display")
	p.bind(&remove, "gtk_style_context_remove_provider_for_display")
	p.bind(&p.overflow, "gtk_widget_set_overflow")
	p.bind(&p.target, "gtk_widget_pick")
	css := cssNew()
	cssLoad(css, "window > overlay {background-color: white;} button {background: #ff00ff; min-width:0; min-height:0; padding:0; border:0; border-radius:0; outline:none; box-shadow:none; transition:none;} button.fraction-second {background: #00ffff;}", -1)
	add(display(), css, 800)
	p.clicked = purego.NewCallback(func(w, _ uintptr) { p.clicks[w]++ })
	var xdisplay func(uintptr) uintptr
	p.bind(&xdisplay, "gdk_x11_display_get_xdisplay")
	x := xdisplay(display())
	lib, err := purego.Dlopen("libXtst.so.6", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		p.t.Fatal(err)
	}
	var motion func(uintptr, int32, int32, int32, uintptr) int32
	var button, key func(uintptr, uint32, int32, uintptr) int32
	var code func(uintptr, uintptr) uint8
	var sync func(uintptr, int32) int32
	purego.RegisterLibFunc(&motion, lib, "XTestFakeMotionEvent")
	purego.RegisterLibFunc(&button, lib, "XTestFakeButtonEvent")
	purego.RegisterLibFunc(&key, lib, "XTestFakeKeyEvent")
	purego.RegisterLibFunc(&code, lib, "XKeysymToKeycode")
	purego.RegisterLibFunc(&sync, lib, "XSync")
	send := func(ok int32) {
		if ok == 0 {
			p.t.Fatal("XTEST failed")
		}
		sync(x, 0)
		p.pump(6)
	}
	p.motion = func(i, j int) { send(motion(x, -1, int32(i), int32(j), 0)) }
	event := func(isKey bool, n int, down bool) {
		var press int32
		if down {
			press = 1
		}
		if isKey {
			send(key(x, uint32(code(x, uintptr(n))), press, 0))
		} else {
			send(button(x, uint32(n), press, 0))
		}
	}
	p.mouse = func(n int, down bool) { event(false, n, down) }
	p.key = func(n int, down bool) { event(true, n, down) }
	return func() { remove(display(), css); p.d.api.unref(css); purego.Dlclose(lib) }
}
func (p *clipProbe) pump(ms int) {
	end := time.Now().Add(time.Duration(ms) * time.Millisecond)
	for {
		for p.d.api.iteration(p.d.context, 0) != 0 {
		}
		if time.Now().After(end) {
			return
		}
		time.Sleep(time.Millisecond)
	}
}
func (p *clipProbe) click(x, y int) { p.motion(x, y); p.mouse(1, true); p.mouse(1, false); p.pump(10) }
func (p *clipProbe) check(ok bool, format string, args ...any) {
	if !ok {
		p.failed = true
		p.t.Logf("REJECT "+format, args...)
	}
}
func (p *clipProbe) button() uintptr {
	b := p.d.api.buttonNew("")
	p.clicks[b] = 0
	p.d.api.connect(b, "clicked", p.clicked, 0, 0, 0)
	return b
}
func (p *clipProbe) pick(x, y int) uintptr { return p.target(p.client, float64(x), float64(y), 0) }
func (p *clipProbe) snapshot() {
	w, h := p.d.api.width(p.client), p.d.api.height(p.client)
	var err error
	p.pixels, err = renderPixels(p.d.library, p.win, p.client, w, h, p.t.TempDir()+"/clip.png")
	if err != nil {
		p.t.Fatal(err)
	}
	p.stride = int(w)
}
func (p *clipProbe) ink(x, y int) bool {
	i := (y*p.stride + x) * 4
	return p.pixels[i] > 240 && p.pixels[i+1] < 15 && p.pixels[i+2] > 240
}
func (p *clipProbe) control() {
	a := p.d.api
	b := p.button()
	a.size(b, 400, 80)
	a.put(p.root, b, 250, 20)
	p.pump(60)
	p.snapshot()
	p.click(550, 60)
	var r [4]float32
	if a.computeBounds(b, p.root, &r) == 0 || r != [4]float32{250, 20, 400, 80} || !p.ink(550, 60) || !p.d.descendant(p.pick(550, 60), b) || p.clicks[b] != 1 {
		p.t.Fatalf("invalid unclipped control %v clicks=%d", r, p.clicks[b])
	}
	p.t.Logf("800/250/300 Bounds=(250,20,400,80) Clip=(250,20,250,80) unclipped GTK=%v x550 ink+pick+click=1", r)
	a.remove(p.root, b)
}

//go:build linux && amd64

package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/designersurface"
	"github.com/ebitengine/purego"
)

func init() {
	extraScenarios["designer-surface"] = designerSurfaceScenario
}

// Requires an isolated X11 display with no window manager (xvfb-run).
func TestNativeDesignerSurface(t *testing.T) {
	if os.Getenv("GOLPHI_NATIVE_DESIGNER") != "1" {
		t.Skip("set GOLPHI_NATIVE_DESIGNER=1 under xvfb-run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_RUN_TEST=designer-surface")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	t.Log(string(output))
}

func designerSurfaceScenario() {
	form := NewForm()
	form.SetTitle("Golphi drawing probe")
	form.SetClientSize(320, 220)
	panel := NewPanel(form)
	panel.SetBounds(0, 0, 320, 220)
	require(panel.SetParent(form) == nil)

	painted := make(chan struct{})
	var painting, quitQueued, moved bool
	var clicks, startX int
	boxX := 10
	s := &designersurface.Surface{
		Scene: func(w, h int) []designersurface.Box {
			require(w == 320 && h == 220)
			if !painting {
				painting = true
				close(painted)
			}
			if moved && !quitQueued {
				quitQueued = true
				require(Post(func() { form.Destroy() }) == nil)
			}
			return []designersurface.Box{{Rect: designersurface.Rect{X: boxX, Y: 15, Width: 120, Height: 100}, Label: "Рамка", Selected: true}}
		},
		DragStart: func(x, y int) { startX = x },
		DragMove:  func(x, y int) { boxX = 10 + x - startX },
		DragEnd: func(x, y int) {
			if x == startX {
				clicks++
			} else {
				require(x-startX == 35 && boxX == 45)
				moved = true
			}
		},
	}
	require(designersurface.Attach(panel, s) == nil)
	go func() {
		<-painted
		nativeDesignerMouse()
	}()
	require(form.Run() == nil)
	require(moved && clicks == 1 && quitQueued && boxX == 45)
	fmt.Printf("native designer surface PASS: clicks=%d finalBoxX=%d drawAfterDrag=%t\n", clicks, boxX, quitQueued)
}

func nativeDesignerMouse() {
	dlopen := func(name string) uintptr {
		lib, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
		require(err == nil)
		return lib
	}
	x11, xtst := dlopen("libX11.so.6"), dlopen("libXtst.so.6")
	defer purego.Dlclose(xtst)
	defer purego.Dlclose(x11)
	var open func(uintptr) uintptr
	var closeDisplay func(uintptr) int32
	var sync func(uintptr, int32) int32
	var motion func(uintptr, int32, int32, int32, uintptr) int32
	var button func(uintptr, uint32, int32, uintptr) int32
	purego.RegisterLibFunc(&open, x11, "XOpenDisplay")
	purego.RegisterLibFunc(&closeDisplay, x11, "XCloseDisplay")
	purego.RegisterLibFunc(&sync, x11, "XSync")
	purego.RegisterLibFunc(&motion, xtst, "XTestFakeMotionEvent")
	purego.RegisterLibFunc(&button, xtst, "XTestFakeButtonEvent")
	display := open(0)
	require(display != 0)
	defer closeDisplay(display)
	step := func(status int32) {
		require(status != 0)
		sync(display, 0)
		time.Sleep(45 * time.Millisecond)
	}
	step(motion(display, 0, 48, 90, 0))
	step(button(display, 1, 1, 0))
	step(button(display, 1, 0, 0))
	step(button(display, 1, 1, 0))
	step(motion(display, 0, 83, 105, 0))
	step(button(display, 1, 0, 0))
}

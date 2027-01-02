//go:build linux && amd64

package ui

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/ebitengine/purego"
)

// One scale per isolated 24-bit Xvfb display without a window manager.
// Unlike runExtendedControlsScenario this preserves the requested scale.
func cyclesRun(t *testing.T, name string) {
	t.Helper()
	if os.Getenv("GOLPHI_NATIVE_CONSTRAINTS") != "1" {
		t.Skip("set GOLPHI_NATIVE_CONSTRAINTS=1 and GDK_SCALE=1 or 2 under xvfb-run")
	}
	if scale := os.Getenv("GDK_SCALE"); scale != "1" && scale != "2" {
		t.Fatal("set GDK_SCALE=1 or 2")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_RUN_TEST="+name, "GTK_CSD=0", "G_DEBUG=fatal-criticals")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Log(string(out))
}

// Include clip hosts, layers and GTK's own children. Never walk a released tree.
func cyclesTrack(lib, root uintptr) func() (total, released int, identical bool) {
	var first, next func(uintptr) uintptr
	var weak func(uintptr, uintptr, uintptr)
	purego.RegisterLibFunc(&first, lib, "gtk_widget_get_first_child")
	purego.RegisterLibFunc(&next, lib, "gtk_widget_get_next_sibling")
	purego.RegisterLibFunc(&weak, lib, "g_object_weak_ref")
	widgets := func() []uintptr {
		var all []uintptr
		var visit func(uintptr)
		visit = func(w uintptr) {
			all = append(all, w)
			for child := first(w); child != 0; child = next(child) {
				visit(child)
			}
		}
		visit(root)
		return all
	}
	original := widgets()
	released := 0
	gone := purego.NewCallback(func(uintptr, uintptr) { released++ })
	for _, w := range original {
		weak(w, gone, 0)
	}
	return func() (int, int, bool) {
		return len(original), released, released == 0 && slices.Equal(original, widgets())
	}
}

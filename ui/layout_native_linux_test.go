//go:build linux && amd64

package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func init() { extraScenarios["native-layout"] = nativeLayoutScenario }

func TestNativeAnchoredLayout(t *testing.T) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" || os.Getenv("GOLPHI_NATIVE_WM_CLOSE") != "1" {
		t.Skip("requires GTK X11, wmctrl and a window manager")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_RUN_TEST=native-layout")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", ctx.Err(), err, out)
	}
	t.Log(string(out))
}

func nativeLayoutScenario() {
	title := fmt.Sprintf("Golphi anchored layout %d", os.Getpid())
	f := NewForm()
	f.SetTitle(title)
	f.SetClientSize(900, 600)
	f.SetResizable(true)
	f.SetMinClientSize(640, 420)
	panel := NewPanel(f)
	require(panel.SetParent(f) == nil)
	require(panel.SetBounds(250, 80, 630, 470) == nil)
	require(panel.SetAnchors(AnchorLeft|AnchorRight|AnchorTop|AnchorBottom) == nil)
	edit := NewEdit(f)
	require(edit.SetParent(panel) == nil)
	require(edit.SetBounds(400, 10, 200, 40) == nil)
	require(edit.SetAnchors(AnchorRight|AnchorTop) == nil)
	edit.SetText("Привет 🌍")
	edit.SetOnChange(func() { panic("unexpected edit notification") })
	forms, panels := 0, 0
	f.SetOnResize(func() {
		forms++
		w, h := f.ClientSize()
		x, y, pw, ph := panel.Bounds()
		ex, _, _, _ := edit.Bounds()
		fmt.Printf("client=%dx%d panel=%dx%d edit x=%d\n", w, h, pw, ph, ex)
		require(x == 250 && y == 80 && pw == w-270 && ph == h-130 && ex == pw-230)
		require(edit.Text() == "Привет 🌍")
	})
	panel.SetOnResize(func() {
		panels++
		require(forms == panels)
		w, h := f.ClientSize()
		switch panels {
		case 1:
			require(w == 900 && h == 600)
			// Wait for the X11 window to become managed before asking the WM
			// to resize below the configured minimum.
			go func() {
				for range 100 {
					if exec.Command("wmctrl", "-F", "-r", title, "-e", "0,-1,-1,320,200").Run() == nil {
						return
					}
					time.Sleep(20 * time.Millisecond)
				}
				panic("wmctrl did not find layout window")
			}()
		case 2:
			require(w == 640 && h == 420)
			require(Post(func() { ok, err := f.Close(); require(ok == CloseAccepted && err == nil) }) == nil)
		default:
			panic("duplicate layout notification")
		}
	})
	if err := f.Run(); err != nil {
		panic(err)
	}
	require(forms == 2 && panels == 2)
}

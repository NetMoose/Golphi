//go:build linux && amd64

package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/ui"
)

// Enter Run on the startup thread in an isolated process.
func TestMain(m *testing.M) {
	if os.Getenv("GOLPHI_PREVIEW_CHILD") == "1" {
		if err := comparePreview(); err != nil {
			panic(err)
		}
		return
	}
	os.Exit(m.Run())
}

func TestNativeLayoutPreview(t *testing.T) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" || os.Getenv("GOLPHI_NATIVE_WM_CLOSE") != "1" {
		t.Skip("requires GTK X11, wmctrl and a window manager")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_PREVIEW_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", ctx.Err(), err, out)
	}
	t.Log(string(out))
}

func comparePreview() error {
	var e editor
	if err := e.load("../../examples/designer-notes/anchored.form.json"); err != nil {
		return err
	}
	e.doc.Title = fmt.Sprintf("Golphi preview %d", os.Getpid())
	f, controls, err := e.doc.Build()
	if err != nil {
		return err
	}
	matched := 0
	f.SetOnResize(func() {
		w, h := f.ClientSize()
		e.minimum = matched == 1
		if image.Pt(w, h) != e.client() {
			panic(fmt.Sprintf("unexpected client %dx%d", w, h))
		}
		// At scale 1 compare every top-level rectangle after removing the
		// designer canvas padding, including the list and the multiline field.
		scene := e.scene(1024, 768)
		if len(scene) != len(controls)+1 {
			panic("incomplete preview")
		}
		for _, s := range scene[1:] {
			x, y, width, height := controls[s.id].(interface{ Bounds() (int, int, int, int) }).Bounds()
			want := s.bounds.Sub(e.view.page.Min)
			got := image.Rect(x, y, x+width, y+height)
			if want != got {
				panic(fmt.Sprintf("%s preview %v, live %v", s.id, want, got))
			}
		}
		fmt.Printf("%dx%d matched %d controls\n", w, h, len(controls))
		matched++
		if matched == 2 {
			if ok, err := f.Close(); err != nil || ok != ui.CloseAccepted {
				panic("close failed")
			}
			return
		}
		go func(title string) {
			for range 100 {
				if exec.Command("wmctrl", "-F", "-r", title, "-e", "0,-1,-1,320,200").Run() == nil {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			panic("window not managed")
		}(e.doc.Title)
	})
	if err := f.Run(); err != nil {
		return err
	}
	if matched != 2 {
		return fmt.Errorf("matched %d sizes", matched)
	}
	return nil
}

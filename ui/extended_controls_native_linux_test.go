//go:build linux && amd64

package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func init() { extraScenarios["extended-controls"] = extendedControlsScenario }

// Requires an isolated X11 display with no window manager (xvfb-run).
func TestNativeExtendedControlsIntegration(t *testing.T) {
	runExtendedControlsScenario(t, "extended-controls")
}

func runExtendedControlsScenario(t *testing.T, name string) {
	t.Helper()
	if os.Getenv("GOLPHI_NATIVE_DESIGNER") != "1" {
		t.Skip("set GOLPHI_NATIVE_DESIGNER=1 under xvfb-run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_RUN_TEST="+name, "GTK_CSD=0", "GDK_SCALE=1", "G_DEBUG=fatal-criticals")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	t.Log(string(output))
}

func extendedControlsScenario() {
	form := NewForm()
	form.SetTitle("Golphi extended controls")
	form.SetClientSize(460, 420)
	panel := NewPanel(form)
	panel.SetBounds(20, 20, 390, 385)
	check, combo, list, memo := NewCheckBox(form), NewComboBox(form), NewListBox(form), NewMemo(form)
	check.SetBounds(15, 14, 220, 36)
	check.SetText("Проверка")
	combo.SetBounds(15, 65, 200, 36)
	list.SetBounds(15, 120, 240, 85)
	memo.SetBounds(15, 225, 260, 120)
	options := []string{"First", "Second"}
	combo.SetItems(options)
	list.SetItems(options)
	require(combo.SetSelectedIndex(0) == nil && list.SetSelectedIndex(0) == nil)
	const original = "Alpha\nBeta"
	const final = "Первый\nИтог"
	memo.SetText(original)
	require(check.SetParent(panel) == nil && combo.SetParent(panel) == nil && list.SetParent(panel) == nil && memo.SetParent(panel) == nil)

	var checks []bool
	var combos, lists []int
	var memos []string
	memoDelivered := make(chan struct{}, 2)
	check.SetOnChange(func() { checks = append(checks, check.Checked()) })
	combo.SetOnChange(func() { combos = append(combos, combo.SelectedIndex()) })
	list.SetOnChange(func() { lists = append(lists, list.SelectedIndex()) })
	memo.SetOnChange(func() {
		memos = append(memos, memo.Text())
		if len(memos) == 1 {
			memo.SetText("intermediate")
			memo.SetText(final)
			require(memo.Text() == final && len(memos) == 1)
		} else {
			memoDelivered <- struct{}{}
		}
	})

	d := &nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}
	newDriver = func() backend.Driver { return d }
	d.start = func() {
		app := form.runtime.(*application)
		nativeText := func() string {
			text, err := d.Driver.Text(app.peers[&memo.component])
			require(err == nil)
			return text
		}
		peers := func() [5]backend.Peer {
			return [5]backend.Peer{app.peers[&panel.component], app.peers[&check.component], app.peers[&combo.component], app.peers[&list.component], app.peers[&memo.component]}
		}
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			call := func(fn func()) {
				done := make(chan struct{})
				require(Post(func() { fn(); close(done) }) == nil)
				<-done
			}
			call(func() {
				require(panel.SetParent(form) == nil)
				require(!check.Checked() && combo.SelectedIndex() == 0 && list.SelectedIndex() == 0 && nativeText() == original)
				require(len(checks)+len(combos)+len(lists)+len(memos) == 0)
			})
			time.Sleep(100 * time.Millisecond)
			x.click(48, 48)
			x.click(100, 103)
			x.key("End")
			x.key("Return")
			x.click(100, 172)
			x.click(65, 260)
			x.key("Control_L", "End")
			x.key("x")
			<-memoDelivered
			call(func() {
				if !slices.Equal(checks, []bool{true}) || !slices.Equal(combos, []int{1}) || !slices.Equal(lists, []int{1}) || !slices.Equal(memos, []string{original + "x", final}) {
					panic(fmt.Sprintf("native events: check=%v combo=%v list=%v memo=%q", checks, combos, lists, memos))
				}
				require(nativeText() == final)
				memo.SetText(final)
				require(len(memos) == 2)
				old := peers()
				require(panel.SetParent(nil) == nil)
				require(peers() == [5]backend.Peer{})
				require(panel.SetParent(form) == nil)
				for i, peer := range peers() {
					require(peer != 0 && peer != old[i])
				}
				require(check.Checked() && combo.SelectedIndex() == 1 && list.SelectedIndex() == 1 &&
					slices.Equal(combo.Items(), options) && slices.Equal(list.Items(), options) && nativeText() == final)
				require(len(checks) == 1 && len(combos) == 1 && len(lists) == 1 && len(memos) == 2)
			})
			time.Sleep(100 * time.Millisecond)
			x.click(48, 48)
			x.click(100, 103)
			x.key("Home")
			x.key("Return")
			x.click(100, 149)
			x.click(65, 260)
			x.key("Control_L", "End")
			x.key("y")
			<-memoDelivered
			call(func() {
				if !slices.Equal(checks, []bool{true, false}) || !slices.Equal(combos, []int{1, 0}) || !slices.Equal(lists, []int{1, 0}) ||
					!slices.Equal(memos, []string{original + "x", final, final + "y"}) || nativeText() != final+"y" {
					panic(fmt.Sprintf("reattached native events: check=%v combo=%v list=%v memo=%q", checks, combos, lists, memos))
				}
				form.Destroy()
			})
		}()
	}
	if err := form.Run(); err != nil {
		panic(err)
	}
	fmt.Printf("native extended controls PASS: check=%v combo=%v list=%v memo=%q; reattachment silent\n", checks, combos, lists, memos)
}

type extendedControlInput struct {
	display       uintptr
	close         func()
	delay         func(int32)
	motion        func(uintptr, int32, int32, int32, uintptr) int32
	button, press func(uintptr, uint32, int32, uintptr) int32
	symbol        func(string) uintptr
	keycode       func(uintptr, uintptr) uint8
}

func openExtendedControlInput() *extendedControlInput {
	dlopen := func(name string) uintptr {
		lib, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
		require(err == nil)
		return lib
	}
	x11, xtst := dlopen("libX11.so.6"), dlopen("libXtst.so.6")
	x := new(extendedControlInput)
	var open func(uintptr) uintptr
	var closeDisplay func(uintptr) int32
	var sync func(uintptr, int32) int32
	purego.RegisterLibFunc(&open, x11, "XOpenDisplay")
	purego.RegisterLibFunc(&closeDisplay, x11, "XCloseDisplay")
	purego.RegisterLibFunc(&sync, x11, "XSync")
	purego.RegisterLibFunc(&x.symbol, x11, "XStringToKeysym")
	purego.RegisterLibFunc(&x.keycode, x11, "XKeysymToKeycode")
	purego.RegisterLibFunc(&x.motion, xtst, "XTestFakeMotionEvent")
	purego.RegisterLibFunc(&x.button, xtst, "XTestFakeButtonEvent")
	purego.RegisterLibFunc(&x.press, xtst, "XTestFakeKeyEvent")
	x.display = open(0)
	require(x.display != 0)
	x.close = func() {
		closeDisplay(x.display)
		_ = purego.Dlclose(xtst)
		_ = purego.Dlclose(x11)
	}
	x.delay = func(result int32) {
		require(result != 0)
		sync(x.display, 0)
		time.Sleep(55 * time.Millisecond)
	}
	return x
}

func (x *extendedControlInput) click(col, row int32) {
	x.delay(x.motion(x.display, 0, col, row, 0))
	x.delay(x.button(x.display, 1, 1, 0))
	x.delay(x.button(x.display, 1, 0, 0))
}

func (x *extendedControlInput) key(names ...string) {
	codes := make([]uint32, len(names))
	for i, name := range names {
		codes[i] = uint32(x.keycode(x.display, x.symbol(name)))
		require(codes[i] != 0)
		x.delay(x.press(x.display, codes[i], 1, 0))
	}
	for i := len(codes) - 1; i >= 0; i-- {
		x.delay(x.press(x.display, codes[i], 0, 0))
	}
}

// Requires the same isolated X11 display as the extended controls scenario.
func nativeDispatchInput(_ backend.Driver, _, _ backend.Peer) (click, typeX, release func()) {
	x := openExtendedControlInput()
	return func() { x.click(65, 40) }, func() { x.click(65, 110); x.key("x") }, x.close
}

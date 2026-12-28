//go:build (linux || windows) && amd64

package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() {
	extraScenarios["native-chain"] = func() { nativeDispatchScenario(false) }
	extraScenarios["native-stress"] = func() { nativeDispatchScenario(true) }
}

func TestNativeNotificationChainWithoutPost(t *testing.T) { runNativeDispatch(t, "native-chain") }
func TestNativeDispatchStress(t *testing.T)               { runNativeDispatch(t, "native-stress") }

func runNativeDispatch(t *testing.T, scenario string) {
	if os.Getenv("GOLPHI_NATIVE_DISPATCH") != "1" {
		t.Skip("set GOLPHI_NATIVE_DISPATCH=1 on Windows or under xvfb-run on Linux")
	}
	// Only the parent enforces the deadline. No watchdog wakes the UI loop.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_RUN_TEST="+scenario, "GTK_CSD=0", "GDK_SCALE=1", "GDK_BACKEND=x11")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", ctx.Err(), err, out)
	}
	t.Log(string(out))
}

func nativeDispatchScenario(stress bool) {
	f := NewForm()
	f.SetTitle("Golphi native dispatch")
	f.SetClientSize(360, 240)
	button := NewButton(f)
	button.SetText("Continue")
	button.SetBounds(20, 20, 160, 48)
	first, second := NewEdit(f), NewEdit(f)
	first.SetBounds(20, 90, 280, 46)
	second.SetBounds(20, 160, 280, 46)
	require(button.SetParent(f) == nil && first.SetParent(f) == nil && second.SetParent(f) == nil)
	d := &nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}
	newDriver = func() backend.Driver { return d }
	finish := func() {
		ok, err := f.Close()
		require(ok == CloseAccepted && err == nil)
	}

	var clicks, firstPass, secondPass, posts, inputAt int
	ready := make(chan struct{})
	typed := make(chan struct{})
	input := &first.component
	if stress {
		changed := func() {
			require(input.text == "x" && inputAt == 0 && posts >= 64)
			inputAt = posts
		}
		// GTK batches native Memo signals separately from the UI queues.
		if runtime.GOOS == "linux" {
			memo := NewMemo(f)
			memo.SetBounds(20, 90, 280, 60)
			require(first.SetParent(nil) == nil && memo.SetParent(f) == nil)
			input = &memo.component
			memo.SetOnChange(changed)
		} else {
			first.SetOnChange(changed)
		}
		button.SetOnClick(func() {
			clicks++
			require(inputAt > 0 && posts > inputAt)
			finish()
		})
	} else {
		button.SetOnClick(func() {
			clicks++
			require(clicks == 1 && d.callbackDepth > 0)
			first.SetText("one")
			require(first.Text() == "one" && firstPass == 0)
		})
		first.SetOnChange(func() {
			require(clicks == 1 && firstPass == 0 && first.Text() == "one" && d.callbackDepth == 0)
			firstPass = d.passes
			second.SetText("two")
			require(second.Text() == "two" && secondPass == 0)
		})
		second.SetOnChange(func() {
			require(firstPass > 0 && secondPass == 0 && second.Text() == "two" && d.callbackDepth == 0)
			secondPass = d.passes
			require(secondPass == firstPass+1)
			finish()
		})
	}

	done := make(chan struct{})
	d.start = func() {
		peers := f.runtime.(*application).peers
		click, typeX, release := nativeDispatchInput(d.Driver, peers[&button.component], peers[input])
		go func() {
			defer close(done)
			defer release()
			time.Sleep(250 * time.Millisecond)
			if stress {
				var replenish func()
				replenish = func() {
					posts++
					require(Post(replenish) == nil)
					if posts == 64 {
						close(ready)
					}
					if inputAt > 0 && posts == inputAt+64 {
						close(typed)
					}
				}
				require(Post(replenish) == nil)
				<-ready
				typeX()
				<-typed
			}
			click()
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
	<-done
	require(clicks == 1)
	if stress {
		require(posts > inputAt && inputAt > 0)
		fmt.Printf("native stress PASS: posts at input=%d at close=%d\n", inputAt, posts)
	} else {
		require(firstPass > 0 && secondPass == firstPass+1 && posts == 0)
		fmt.Printf("native chain PASS: one click, OnChange passes=%d,%d, no Post\n", firstPass, secondPass)
	}
}

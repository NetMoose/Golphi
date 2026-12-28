//go:build (linux || windows) && amd64

package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() {
	extraScenarios["native-modeless"] = nativeModelessScenario
}

func TestNativeModelessApplication(t *testing.T) {
	if os.Getenv("GOLPHI_NATIVE_MODELESS") != "1" {
		t.Skip("set GOLPHI_NATIVE_MODELESS=1 on a graphical desktop")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_RUN_TEST=native-modeless")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", ctx.Err(), err, out)
	}
	t.Log(string(out))
}

type modelessObserver struct {
	*nativeObserver
	backend.WindowVisibility
	backend.WindowInput
	blocked map[backend.Peer]bool
}

func (o *modelessObserver) SetInputEnabled(id backend.Peer, enabled bool) error {
	if err := o.WindowInput.SetInputEnabled(id, enabled); err != nil {
		return err
	}
	o.blocked[id] = !enabled
	return nil
}

func nativeModelessScenario() {
	app := NewApplication()
	main := NewForm()
	main.SetTitle("Golphi native modeless main")
	app.SetMainForm(main)

	native := newDriver()
	windows := native.(backend.WindowVisibility)
	observer := &modelessObserver{
		nativeObserver: &nativeObserver{
			Driver:       native,
			destroyed:    make(map[backend.Peer]bool),
			destroyCalls: make(map[backend.Peer]int),
		},
		WindowVisibility: windows,
		WindowInput:      native.(backend.WindowInput),
		blocked:          make(map[backend.Peer]bool),
	}
	newDriver = func() backend.Driver { return observer }

	closed := make(chan struct{})
	observer.start = func() {
		go func() {
			// Start in the native loop and exercise the real cross-thread wake.
			require(Post(func() {
				runtime := main.runtime.(*application)
				settings := NewForm()
				settings.SetTitle("Golphi native modeless settings")
				edit := NewEdit(settings)
				edit.SetText("prepared")
				require(edit.SetParent(settings) == nil)
				changes := 0
				edit.SetOnChange(func() {
					changes++
					require(changes == 1 && edit.Text() == "native edit")
					require(Post(func() {
						edit.SetText("destroy before delivery")
						require(changes == 1 && edit.Text() == "destroy before delivery")
						if result, err := settings.Close(); result != CloseAccepted || err != nil {
							panic("settings close failed")
						}
						require(settings.Destroyed() && edit.Destroyed() && !edit.pending)
						require(changes == 1)
						observer.nativeModelessExit(app, main, closed)
					}) == nil)
				})
				require(app.Show(settings) == nil && changes == 0)
				editPeer := runtime.peers[&edit.component]
				settingsPeer := runtime.peers[&settings.component]
				require(editPeer != 0 && settingsPeer != 0)
				require(settings.runtime == main.runtime && edit.runtime == main.runtime)
				require(app.Show(settings) == nil && runtime.peers[&settings.component] == settingsPeer)
				require(settings.Hide() == nil && main.Hide() == nil)

				go func() {
					time.Sleep(100 * time.Millisecond)
					require(Post(func() {
						require(app.Show(main) == nil && app.Show(settings) == nil)
						require(runtime.peers[&settings.component] == settingsPeer)
						require(runtime.peers[&edit.component] == editPeer)
						require(edit.Text() == "prepared" && changes == 0)
						edit.SetText("native edit")
						actual, err := observer.Driver.Text(editPeer)
						require(err == nil && actual == "native edit" && edit.Text() == actual)
						require(changes == 0 && observer.changes > 0)

						settings.SetOnCloseQuery(func() bool {
							settings.SetTitle("close was canceled")
							return false
						})
						result, err := settings.Close()
						require(result == CloseCancelled && err == nil && !settings.Destroyed())
						require(settings.Title() == "close was canceled")
						settings.SetOnCloseQuery(nil)
						require(changes == 0)
					}) == nil)
				}()
			}) == nil)
		}()
	}
	if err := app.Run(); err != nil {
		panic(err)
	}
	<-closed
	require(len(observer.destroyed) == 4 && len(observer.destroyCalls) == 4)
	for _, calls := range observer.destroyCalls {
		require(calls == 1)
	}
	fmt.Println("native modeless PASS: two form trees, restore after hiding all windows, deferred exit veto, input restoration and release")
}

func (o *modelessObserver) nativeModelessExit(app *Application, main *Form, closed chan struct{}) {
	hidden := NewForm()
	hidden.SetTitle("Golphi native modeless hidden")
	require(app.Show(hidden) == nil && hidden.Hide() == nil)
	mainPeer := main.runtime.(*application).peers[&main.component]
	queries := 0
	hidden.SetOnCloseRequest(func(request *CloseRequest) {
		queries++
		require(request.Reason() == CloseReasonApplication)
		if queries == 2 {
			request.Accept()
			return
		}
		request.Defer()
		require(Post(func() {
			require(o.blocked[mainPeer])
			main.SetTitle("updated during exit")
			require(main.Title() == "updated during exit")
			request.Cancel()
		}) == nil)
	})
	result, err := main.Close()
	require(result == ClosePending && err == nil && queries == 1)
	require(main.CloseAsync(func(result CloseResult, err error) {
		require(result == CloseCancelled && err == nil && !hidden.Destroyed() && !o.blocked[mainPeer])
		require(Post(func() {
			result, err := main.Close()
			require(result == CloseAccepted && err == nil && queries == 2)
			require(Post(func() {}) != nil)
			close(closed)
		}) == nil)
	}) == nil)
}

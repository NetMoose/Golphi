//go:build linux && amd64

package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/uithread"
)

func init() { extraScenarios["native-message-close"] = nativeMessageClose }

// Run XTest on a private display so keystrokes never target the desktop.
func TestNativeMessageDialogCloseAsync(t *testing.T) {
	if os.Getenv("GOLPHI_NATIVE_DIALOG") != "1" {
		t.Skip("set GOLPHI_NATIVE_DIALOG=1 with xvfb-run installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "xvfb-run", "-a", os.Args[0])
	cmd.Env = append(os.Environ(), "GOLPHI_RUN_TEST=native-message-close", "GDK_BACKEND=x11", "GTK_CSD=0", "G_DEBUG=fatal-criticals")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", ctx.Err(), err, out)
	}
	t.Log(string(out))
}

func nativeMessageClose() {
	f := NewForm()
	f.SetTitle("Message dialog owner")
	confirm := NewMessageDialog(f)
	confirm.SetOptions(MessageDialogOptions{Title: "Question", Message: "Save changes?", Detail: "Document", Kind: MessageQuestion, Buttons: SaveDiscardCancel, DefaultButton: DialogDiscard})
	driver := newDriver()
	observer := &nativeObserver{Driver: driver, destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}
	newDriver = func() backend.Driver {
		return &struct {
			*nativeObserver
			backend.Messenger
			backend.WindowInput
		}{observer, driver.(backend.Messenger), driver.(backend.WindowInput)}
	}

	var queries, posts, answers, completions int
	f.SetOnCloseRequest(func(q *CloseRequest) {
		queries++
		q.Defer()
		if queries == 1 {
			// Immediate failure must leave the request available for explicit cancellation.
			require(f.MessageDialog(MessageDialogOptions{DefaultButton: DialogSave}, func(DialogResult, error) { panic("callback after launch error") }) != nil)
			q.Cancel()
			return
		}
		require(confirm.Show(func(result DialogResult, err error) {
			answers++
			fmt.Println("answer", answers, result, err)
			require(uithread.IsUI() && err == nil && posts == answers)
			if answers == 1 {
				require(result == DialogCancel)
				q.Cancel()
			} else {
				require(result == DialogDiscard && answers == 2)
				q.Accept()
			}
		}) == nil)
		require(Post(func() {
			posts++
			fmt.Println("post during Defer", posts)
			key := "Escape"
			if posts == 2 {
				key = "Return"
			}
			go func() {
				time.Sleep(150 * time.Millisecond)
				x := openExtendedControlInput()
				defer x.close()
				x.delay(x.motion(x.display, 0, 30, 30, 0))
				x.key(key)
			}()
		}) == nil)
	})

	var attempt func()
	attempt = func() {
		require(f.CloseAsync(func(result CloseResult, err error) {
			completions++
			fmt.Println("CloseAsync", completions, result, err)
			require(uithread.IsUI() && err == nil && !f.Destroyed() && completions == queries)
			if completions < 3 {
				require(result == CloseCancelled)
				require(Post(attempt) == nil)
			} else {
				require(result == CloseAccepted)
			}
		}) == nil)
	}
	observer.start = func() { require(Post(attempt) == nil) }
	require(f.Run() == nil)
	require(completions == 3 && posts == 2 && answers == 2)
}

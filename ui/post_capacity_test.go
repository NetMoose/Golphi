package ui

import (
	"errors"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() {
	extraScenarios["post-default-form"] = func() { defaultPostLimit(true) }
	extraScenarios["post-default-app"] = func() { defaultPostLimit(false) }
	extraScenarios["post-capacity"] = configuredPostLimit
	extraScenarios["post-capacity-init-failure"] = func() {
		d := &runFake{initErr: errors.New("init failure")}
		newDriver = func() backend.Driver { return d }
		a := NewApplication()
		a.SetMainForm(NewForm())
		require(errors.Is(a.Run(), d.initErr))
		expectPanic(func() { a.SetPostQueueCapacity(1) })
	}
}

func TestPostQueueCapacity(t *testing.T) {
	for _, name := range []string{"post-default-form", "post-default-app", "post-capacity", "post-capacity-init-failure"} {
		t.Run(name, func(t *testing.T) { runGraphScenario(t, name) })
	}
}

func defaultPostLimit(formRun bool) {
	d := &runFake{}
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	a := NewApplication()
	a.SetMainForm(f)
	run := a.Run
	if formRun {
		run = f.Run
	}
	d.loop = func() {
		for range 1024 {
			require(Post(func() {}) == nil)
		}
		require(errors.Is(Post(func() { panic("overflow task ran") }), ErrPostQueueFull))
	}
	require(run() == nil)
	expectPanic(func() { a.SetPostQueueCapacity(3) })
}

func configuredPostLimit() {
	d := &runFake{}
	newDriver = func() backend.Driver { return d }
	a := NewApplication()
	expectPanic(func() { a.SetPostQueueCapacity(0) })
	expectPanic(func() { a.SetPostQueueCapacity(-1) })
	require(a.Run() != nil) // Missing main form does not consume the attempt.
	a.SetPostQueueCapacity(2)
	f := NewForm()
	a.SetMainForm(f)
	b := NewButton(f)
	e := NewEdit(f)
	require(b.SetParent(f) == nil && e.SetParent(f) == nil)
	changes := 0
	e.SetOnChange(func() {
		changes++
		if changes == 1 {
			e.SetText("changed again")
			b.Destroy()
		}
	})

	rejected := func() { panic("rejected task ran") }
	require(errors.Is(Post(nil), ErrNilTask))
	require(errors.Is(Post(rejected), ErrNotRunning))
	var order string
	d.loop = func() {
		a.runtime.now = func() time.Time { return time.Time{} }
		expectPanic(func() { a.SetPostQueueCapacity(3) })
		require(Post(func() {
			order += "A"
			require(Post(func() { order += "C" }) == nil)
			require(errors.Is(Post(rejected), ErrPostQueueFull))
		}) == nil)
		require(Post(func() { order += "B" }) == nil)
		require(errors.Is(Post(nil), ErrNilTask))
		require(errors.Is(Post(rejected), ErrPostQueueFull))
		worker := make(chan error)
		go func() { worker <- Post(rejected) }()
		require(errors.Is(<-worker, ErrPostQueueFull))

		e.SetText("changed")
		require(changes == 1 && order == "")
		require(a.runtime.dispatch() == nil)
		require(a.runtime.peers[&b.component] == 0 && order == "AB")
		for range 3 {
			require(a.runtime.dispatch() == nil)
		}
		require(order == "ABC" && changes == 2)
	}
	require(a.Run() == nil)
	require(errors.Is(Post(nil), ErrNilTask))
	require(errors.Is(Post(rejected), ErrNotRunning))
	expectPanic(func() { a.SetPostQueueCapacity(1) })
}

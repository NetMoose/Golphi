package ui

import (
	"sync/atomic"

	"github.com/NetMoose/Golphi/internal/backend"
)

// Published only after native preparation and withdrawn on stop. Workers never
// access application.running or any component state. Queue's lock serializes
// admission with Stop and fences native Wake calls before driver cleanup.
var postQueue atomic.Pointer[backend.Queue]

var (
	// ErrNilTask означает, что Post вызван с nil.
	ErrNilTask = backend.ErrNilTask
	// ErrNotRunning означает, что Run ещё не готов или уже останавливается.
	ErrNotRunning = backend.ErrNotRunning
	// ErrPostQueueFull означает, что все места в очереди Post заняты.
	ErrPostQueueFull = backend.ErrPostQueueFull
)

// Post ставит fn в очередь UI-потока из любой goroutine. nil означает только
// принятие: остановка может отменить ещё не начатую задачу. Вызов не выполняет
// fn непосредственно, даже с UI-потока; вложенные задачи идут в конец очереди.
// Post проверяет по порядку fn (ErrNilTask), готовность Run (ErrNotRunning)
// и наличие места (ErrPostQueueFull). Post не ждёт освобождения места.
// По умолчанию очередь вмещает 1024 ожидающие задачи, см. [Application.SetPostQueueCapacity].
// При любой ошибке, включая сбой пробуждения UI-потока, задача не принята.
func Post(fn func()) error {
	if fn == nil {
		return backend.ErrNilTask
	}
	q := postQueue.Load()
	if q == nil {
		return backend.ErrNotRunning
	}
	return q.Post(fn)
}

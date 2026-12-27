package main

import (
	"bufio"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
)

// hub tells the open dashboards of an account that something changed, so
// they can read the monitors again.
type hub struct {
	mu     sync.Mutex
	subs   map[int64]map[chan struct{}]bool
	closed chan struct{}
}

func newHub() *hub {
	return &hub{subs: map[int64]map[chan struct{}]bool{}, closed: make(chan struct{})}
}

func (h *hub) subscribe(user int64) chan struct{} {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[user] == nil {
		h.subs[user] = map[chan struct{}]bool{}
	}
	h.subs[user][ch] = true
	return ch
}

func (h *hub) unsubscribe(user int64, ch chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.subs[user], ch)
	if len(h.subs[user]) == 0 {
		delete(h.subs, user)
	}
}

// publish wakes every dashboard of user. One that has not caught up with the
// last change yet needs no second one.
func (h *hub) publish(user int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[user] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// close ends every stream, so the server can shut down.
func (h *hub) close() { close(h.closed) }

// stream sends a "changed" event whenever a monitor of the account changes,
// and a comment now and then so proxies keep the connection open.
func (s *server) stream(c *fiber.Ctx) error {
	user := c.Locals("user").(int64)
	c.Set(fiber.HeaderContentType, "text/event-stream")
	c.Set(fiber.HeaderCacheControl, "no-cache")
	c.Set("X-Accel-Buffering", "no")
	ch := s.events.subscribe(user)
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer s.events.unsubscribe(user, ch)
		keep := time.NewTicker(25 * time.Second)
		defer keep.Stop()
		if _, err := w.WriteString("retry: 5000\n\n"); err != nil || w.Flush() != nil {
			return
		}
		for {
			var msg string
			select {
			case <-s.events.closed:
				return
			case <-ch:
				msg = "data: changed\n\n"
			case <-keep.C:
				msg = ": keep\n\n"
			}
			if _, err := w.WriteString(msg); err != nil {
				return
			}
			if err := w.Flush(); err != nil {
				return
			}
		}
	})
	return nil
}

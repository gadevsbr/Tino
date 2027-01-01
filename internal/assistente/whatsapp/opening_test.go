package whatsapp

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/queue"
)

func TestGuestOpeningCollectsPerContactAndRespectsOwnership(t *testing.T) {
	s := &Service{queue: queue.New()}
	out := make(chan string, 8)
	var paused atomic.Bool

	for key, parts := range map[string][]string{"a": {"Oi", "Bom dia", "Quero um orçamento", "10/02 a 15/02", "Só um casal"}, "b": {"Oi", "Boa tarde"}, "c": {"Oi"}} {
		key, parts := key, parts
		ctx := context.WithValue(context.Background(), guestCheck{}, func() bool { return key != "c" || !paused.Load() })
		s.queue.Enqueue(key, func() {
			for _, part := range parts {
				s.collectOpening(ctx, key, part, 30*time.Millisecond, time.Second, func(c context.Context, body string) {
					if c.Value(openingWaited{}) == nil {
						t.Error("second artificial wait")
					}
					out <- key + " " + body
				})
			}
			if key == "c" { // Simulate takeover for this chat only by invalidating its guard.
				paused.Store(true)
			}
		})
	}
	want := map[string]bool{"a Quero um orçamento 10/02 a 15/02 Só um casal": true, "b oi": true}
	for len(want) > 0 {
		select {
		case text := <-out:
			if !want[text] {
				t.Fatal(text)
			}
			delete(want, text)
		case <-time.After(time.Second):
			t.Fatal(want)
		}
	}
	select {
	case extra := <-out:
		t.Fatal(extra)
	case <-time.After(70 * time.Millisecond):
	}
}

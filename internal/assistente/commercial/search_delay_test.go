package commercial

import (
	"context"
	"testing"
	"time"
)

func TestSearchNoticeOnlyAfterDelay(t *testing.T) {
	sent := make(chan time.Duration, 2)
	start := time.Now()
	stop, err := StartSearch(WithSearchNotice(context.Background(), func(string) error {
		sent <- time.Since(start)
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	select {
	case elapsed := <-sent:
		if elapsed < 3*time.Second {
			t.Fatalf("aviso antecipado em %v", elapsed)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("consulta lenta sem aviso")
	}
}

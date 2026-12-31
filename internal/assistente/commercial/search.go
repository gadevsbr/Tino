package commercial

import (
	"context"
	"time"
)

type searchNotice struct{}

func WithSearchNotice(ctx context.Context, send func(string) error) context.Context {
	return context.WithValue(ctx, searchNotice{}, send)
}

// Stop joins the timer so that progress never follows the actual quote.
func StartSearch(ctx context.Context) (func(), error) {
	send, ok := ctx.Value(searchNotice{}).(func(string) error)
	if !ok {
		return func() {}, nil
	}
	if err := send("Estou consultando as acomodações disponíveis para o período escolhido. Só um instante."); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	timer := time.AfterFunc(15*time.Second, func() {
		defer close(done)
		if ctx.Err() == nil {
			_ = send("Ainda estou verificando as opções. Obrigado por aguardar!")
		}
	})
	return func() {
		if !timer.Stop() {
			<-done
		}
	}, nil
}

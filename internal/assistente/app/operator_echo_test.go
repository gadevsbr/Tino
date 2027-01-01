package app

import (
	"context"
	"strings"
	"testing"
)

func TestOperatorEchoAndCancel(t *testing.T) {
	a, _ := testApp(t)
	ctx := context.Background()
	send := func(msg string) string {
		t.Helper()
		r, err := a.Handle(ctx, "operator", "id", msg)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	start := send("orçamento")
	if !strings.Contains(start, "check-in") {
		t.Fatal(start)
	}
	invalid := send("ontem")
	if !strings.Contains(invalid, "Data inválida") {
		t.Fatal(invalid)
	}
	for _, m := range []string{invalid, start, "Orçamento cancelado. Quando quiser, envie orçamento de novo."} {
		if r := send(m); r != "" {
			t.Fatal(m, r)
		}
	}
	if r := send("Cancelar orçamento"); r != "Orçamento cancelado." {
		t.Fatal(r)
	}
	if _, active, err := a.sessions.Active(ctx, "operator"); active || err != nil {
		t.Fatal(active, err)
	}
	if r := send("cancelar orcamento"); r != "" {
		t.Fatal(r)
	}
}

package commercial

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestGreetingDoesNotChooseHumanOrAdvanceQuote(t *testing.T) {
	calls := 0
	s := fixture(t, func(_ context.Context, _, _, v string) (QuoteReply, error) {
		calls++
		if v != "orçamento" {
			t.Fatalf("unexpected answer %q", v)
		}
		return QuoteReply{Text: "Envie *chegada* e *saída*.", Active: true, DatePrompt: true}, nil
	})
	configure(t, s, Config{Mode: Public})
	s.SetAssistant(func(_ context.Context, r DialogueRequest) (DialogueAnswer, error) {
		return DialogueAnswer{Value: "atendente", Understood: true}, nil
	})
	now := time.Now()
	if r := handle(t, s, "first", "Oi", now); r.Text != welcome || r.Handoff {
		t.Fatal(r)
	}
	for _, g := range []string{"Bom dia!", "Tudo bem?", "Oiii 😊", "Olá, boa noite!"} {
		r := handle(t, s, g, g, now.Add(time.Second))
		if r.Text != "" || r.Handoff {
			t.Fatal(g, r)
		}
	}
	if r := handle(t, s, "unknown", "só um momento", now.Add(2*time.Second)); r.Handoff || !strings.Contains(r.Text, "entrada") || strings.Contains(r.Text, "atendente") {
		t.Fatal(r)
	}
	if r := handle(t, s, "budget", "1", now.Add(3*time.Second)); r.Handoff || !strings.Contains(r.Text, "chegada") {
		t.Fatal(r)
	}
	if r := handle(t, s, "later", "boa tarde", now.Add(4*time.Second)); r.Handoff || r.Text != "" || calls != 1 {
		t.Fatal(r, calls)
	}
}
func TestOpeningExplicitHumanFromFirstMessage(t *testing.T) {
	for _, m := range []string{"Oi, quero falar com um atendente", "atendente", "2", "Bom dia, atendimento humano por favor"} {
		s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) {
			t.Fatal("quote")
			return QuoteReply{}, nil
		})
		configure(t, s, Config{Mode: Public})
		if r := handle(t, s, "first", m, time.Now()); !r.Handoff {
			t.Fatal(m, r)
		}
	}
}

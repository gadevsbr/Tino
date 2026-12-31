package commercial

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLearningSupervised(t *testing.T) {
	ctx := context.Background()
	s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) { return QuoteReply{}, nil })
	configure(t, s, Config{Mode: Public})
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	cfg := LearningSettings{Use: true}
	must(s.ConfigureLearning(ctx, "a", cfg))
	q := "Tem piscina aquecida?"
	answer := "A piscina é aquecida."
	for _, bad := range []string{"PIX para a conta", "Senha do wifi", "Nome do hóspede", "Fica R$ 400", "Desconto especial", "Veja o comprovante", "ana@example.org", "Reserva garantida"} {
		added, e := s.Suggest(ctx, "a", q, bad)
		must(e)
		if added {
			t.Fatal(bad)
		}
	}
	for i := 0; i < 2; i++ {
		added, e := s.Suggest(ctx, "a", q, answer)
		must(e)
		if added != (i == 0) {
			t.Fatal("dedup")
		}
	}
	if s.learned(ctx, "a", q, nil) != "" {
		t.Fatal("pending")
	}
	items, _, e := s.Lessons(ctx, "a")
	must(e)
	if len(items) != 1 {
		t.Fatal(items)
	}
	x := items[0]
	must(s.Review(ctx, "a", "revisor", x, "approved"))
	if s.learned(ctx, "b", q, nil) != "" {
		t.Fatal("other account")
	}
	if v := handle(t, s, "faq", q, time.Now()); !strings.Contains(v.Text, answer) {
		t.Fatal(v)
	}
	calls := 0
	ai := func(ctx context.Context, r DialogueRequest) (DialogueAnswer, error) {
		calls++
		if strings.Contains(r.Message, "maria") || strings.Contains(r.Prompt, answer) || len(r.Options) != 1 {
			t.Fatal(r)
		}
		return DialogueAnswer{Value: "1", Text: "texto indevido", Understood: true}, nil
	}
	if s.learned(ctx, "a", "Maria, a piscina é aquecida?", ai) != answer || calls != 1 {
		t.Fatal("retrieval")
	}
	if s.learned(ctx, "a", "Tem estacionamento?", ai) != "" || calls != 1 {
		t.Fatal("unrelated")
	}
	items, log, e := s.Lessons(ctx, "a")
	must(e)
	if len(log) != 1 || log[0].Actor != "revisor" {
		t.Fatal(log)
	}
	must(s.Review(ctx, "a", "revisor", items[0], "pending"))
	if s.learned(ctx, "a", q, nil) != "" {
		t.Fatal("revoked")
	}
	items, _, e = s.Lessons(ctx, "a")
	must(e)
	must(s.Review(ctx, "a", "revisor", items[0], "removed"))
	added, e := s.Suggest(ctx, "a", q, answer)
	must(e)
	if added {
		t.Fatal("discarded suggestion returned")
	}
}

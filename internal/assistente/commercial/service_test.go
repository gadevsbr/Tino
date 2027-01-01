package commercial

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/database"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
)

func fixture(t *testing.T, quote QuoteFunc) *Service {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "hotel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := New(ctx, db, quote)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func handle(t *testing.T, s *Service, id, text string, now time.Time) Reply {
	t.Helper()
	r, err := s.Handle(context.Background(), Input{Account: "a", Contact: "guest", MessageID: id, Text: text, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func configure(t *testing.T, s *Service, c Config) {
	t.Helper()
	if err := s.Configure(context.Background(), "a", c); err != nil {
		t.Fatal(err)
	}
}

func TestPipelineAndHumanControls(t *testing.T) {
	s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) { return QuoteReply{}, nil })
	configure(t, s, Config{Mode: Public})
	now := time.Now()
	handle(t, s, "pipeline-1", "oi", now)
	items, err := s.Pipeline(context.Background())
	if err != nil || len(items) != 1 || items[0].Stage != "new" || items[0].Contact != "guest" {
		t.Fatalf("pipeline inicial inválido: items=%+v err=%v", items, err)
	}
	if err := s.Pause(context.Background(), "a", "guest"); err != nil {
		t.Fatal(err)
	}
	items, err = s.Pipeline(context.Background())
	if err != nil || items[0].Stage != "human" || !items[0].Paused {
		t.Fatalf("handoff não refletido: items=%+v err=%v", items, err)
	}
	if err := s.Resume(context.Background(), "a", "guest"); err != nil {
		t.Fatal(err)
	}
	items, err = s.Pipeline(context.Background())
	if err != nil || items[0].Paused {
		t.Fatalf("retomada não refletida: items=%+v err=%v", items, err)
	}
	if err = s.Pause(context.Background(), "a", "guest"); err != nil {
		t.Fatal(err)
	}
	if err = s.Reset(context.Background(), "a", "guest"); err != nil {
		t.Fatal(err)
	}
	if items, err = s.Pipeline(context.Background()); err != nil || len(items) != 0 {
		t.Fatalf("atendimento concluído permaneceu no funil: items=%+v err=%v", items, err)
	}
	s.RecordFailure(context.Background(), "catalog", "a", "guest", errors.New("produto indisponível"))
	failures, err := s.Failures(context.Background(), 10)
	if err != nil || len(failures) != 1 || failures[0].Source != "catalog" || failures[0].Contact != "guest" {
		t.Fatalf("falha não auditada: failures=%+v err=%v", failures, err)
	}
}

func TestGreetingChoiceHandoffAnd24HourReset(t *testing.T) {
	s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) { return QuoteReply{}, nil })
	configure(t, s, Config{Mode: Public, FinalMessage1: "mensagem um", FinalMessage2: "mensagem dois"})
	now := time.Now()
	r := handle(t, s, "1", "oi", now)
	for _, want := range []string{"setor de reservas", "*entrada*", "*saída*", "*quantidade de quartos*", "*Quantas pessoas*", "cada quarto", "*idade de cada uma*"} {
		if !strings.Contains(r.Text, want) {
			t.Fatal(want, r.Text)
		}
	}
	if strings.Contains(r.Text, "atendente") || strings.Contains(r.Text, "1 ou 2") {
		t.Fatal(r.Text)
	}
	r = handle(t, s, "2", "quero falar sobre um evento", now.Add(time.Minute))
	if !r.Handoff || !strings.Contains(r.Text, "atendente") {
		t.Fatal(r)
	}
	if err := s.Resume(context.Background(), "a", "guest"); err != nil {
		t.Fatal(err)
	}
	r = handle(t, s, "3", "oi", now.Add(24*time.Hour+time.Minute))
	if !strings.Contains(r.Text, greeting) {
		t.Fatal(r)
	}
}

func TestOperatorTestSessionUsesIsolatedSyntheticContact(t *testing.T) {
	s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) { return QuoteReply{}, nil })
	configure(t, s, Config{Mode: Test, Allowlist: []string{"5573999999999"}})
	now := time.Now()

	guest, err := s.Handle(context.Background(), Input{Account: "a", Contact: "operator-test:557398396028", MessageID: "guest", Text: "oi", Now: now})
	if err != nil || guest.Handled {
		t.Fatalf("synthetic contact escaped test-mode authorization: reply=%+v err=%v", guest, err)
	}
	allowlisted, err := s.Handle(context.Background(), Input{Account: "a", Contact: "5573999999999", MessageID: "allowlisted", Text: "oi", Now: now})
	if err != nil || allowlisted.Handled {
		t.Fatalf("allowlist activated test mode without explicit session: reply=%+v err=%v", allowlisted, err)
	}

	testReply, err := s.Handle(context.Background(), Input{Account: "a", Contact: "operator-test:557398396028", MessageID: "test", Text: "oi", Now: now, TestSession: true})
	if err != nil || !testReply.Handled || !strings.Contains(testReply.Text, greeting) {
		t.Fatalf("isolated operator test did not start: reply=%+v err=%v", testReply, err)
	}
}

func TestBudgetSequenceWaitsForSelectionBeforePaymentInstruction(t *testing.T) {
	categories := []omnibees.Category{{Key: "interna", Name: "Interna", TotalCents: 250420}}
	calls := 0
	s := fixture(t, func(_ context.Context, _, _, text string) (QuoteReply, error) {
		calls++
		if text == "orçamento" {
			return QuoteReply{Text: "quantos quartos", Active: true}, nil
		}
		return QuoteReply{Messages: []string{"mensagem duplicada"}, Categories: categories, Plan: &QuotePlan{CheckIn: "20/11/2026", CheckOut: "22/11/2026", Rooms: []QuoteRoom{{Adults: 2, Ages: []int{3}, Categories: categories}}}}, nil
	})
	configure(t, s, Config{Mode: Public, GroupPhone: "5573988240413", FinalMessage1: "mensagem um", FinalMessage2: "mensagem dois", FinalMessage3: "envie o comprovante"})
	now := time.Now()
	handle(t, s, "1", "oi", now)
	r := handle(t, s, "2", "1", now.Add(time.Minute))
	if !strings.Contains(r.Text, "quantos quartos") {
		t.Fatal(r)
	}
	r = handle(t, s, "3", "fim", now.Add(2*time.Minute))
	if calls != 2 || len(r.AfterCatalog) != 2 || r.AfterCatalog[0] != "mensagem um" || r.AfterCatalog[1] != "mensagem dois" || len(r.Categories) != 1 {
		t.Fatal(r)
	}
	if !strings.Contains(r.SelectionPrompt, "1 — Interna — R$ 2.504,20") || !strings.Contains(r.SelectionPrompt, "*atendente*") || r.Text != "" {
		t.Fatal(r)
	}
	if r.AfterSelection != "" {
		t.Fatal(r.AfterSelection)
	}
	waits, err := s.AwaitingPaymentProof(context.Background(), "a", "guest")
	if err != nil || waits {
		t.Fatalf("proof state=%t err=%v", waits, err)
	}
	r = handle(t, s, "4", "1", now.Add(3*time.Minute))
	if r.PreReservation != nil || r.AfterSelection != "envie o comprovante" {
		t.Fatal(r)
	}
	waits, err = s.AwaitingPaymentProof(context.Background(), "a", "guest")
	if err != nil || !waits {
		t.Fatalf("proof state after selection=%t err=%v", waits, err)
	}
	r = handle(t, s, "media-event", "", now.Add(4*time.Minute))
	if r.Text != "" || r.AfterSelection != "" {
		t.Fatalf("media event repeated message 3: %+v", r)
	}
	pending, err := s.PendingPreReservation(context.Background(), "a", "guest")
	if err != nil || pending == nil || pending.Categories[0].TotalCents != 250420 {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
	if err = s.PaymentProofDelivered(context.Background(), "a", "guest"); err != nil {
		t.Fatal(err)
	}
	pending, err = s.PendingPreReservation(context.Background(), "a", "guest")
	if err != nil || pending == nil || pending.Categories[0].TotalCents != 250420 {
		t.Fatalf("dados perdidos antes da confirmacao financeira: pending=%+v err=%v", pending, err)
	}
	r = handle(t, s, "after-proof", "", now.Add(5*time.Minute))
	if r.Text != "" || r.AfterSelection != "" {
		t.Fatalf("proof confirmation returned to message 3: %+v", r)
	}
}

func TestNumericOneIsMenuChoiceOnlyDuringTriage(t *testing.T) {
	inputs := []string{}
	s := fixture(t, func(_ context.Context, _, _, text string) (QuoteReply, error) {
		inputs = append(inputs, text)
		if text == "orçamento" {
			return QuoteReply{Text: "Para quantos quartos?", Active: true}, nil
		}
		return QuoteReply{Text: "próxima etapa", Active: true}, nil
	})
	configure(t, s, Config{Mode: Public})
	now := time.Now()
	handle(t, s, "1", "oi", now)
	handle(t, s, "2", "1", now.Add(time.Minute))
	r := handle(t, s, "3", "1", now.Add(2*time.Minute))
	if r.Text != "próxima etapa" {
		t.Fatal(r)
	}
	if strings.Join(inputs, ",") != "orçamento,1" {
		t.Fatalf("a quantidade reiniciou o orçamento: %v", inputs)
	}
}

func TestNaturalBudgetPrefillsExplicitFieldsFromFirstRequest(t *testing.T) {
	inputs := []string{}
	s := fixture(t, func(_ context.Context, _, _, text string) (QuoteReply, error) {
		inputs = append(inputs, text)
		prompts := map[string]string{
			"orçamento":  "Qual a data de check-in?",
			"01/04/2027": "Qual a data de check-out?",
			"08/05/2027": "Para quantos quartos?",
			"1":          "Quantos adultos?",
			"2":          "Quantas crianças ficarão neste quarto?",
		}
		return QuoteReply{Text: prompts[text], Active: true}, nil
	})
	s.SetAssistant(func(_ context.Context, req DialogueRequest) (DialogueAnswer, error) {
		values := map[string]string{
			"TRIAGE":                   "orçamento",
			"PUBLIC_QUOTE_CHECKIN":     "01/04/2027",
			"PUBLIC_QUOTE_CHECKOUT":    "08/05/2027",
			"PUBLIC_QUOTE_ROOMS":       "1",
			"PUBLIC_QUOTE_ROOM_ADULTS": "2",
		}
		value := values[req.Step]
		return DialogueAnswer{Value: value, Understood: value != ""}, nil
	})
	configure(t, s, Config{Mode: Public})
	now := time.Now()
	handle(t, s, "prefill-1", "oi", now)
	r := handle(t, s, "prefill-2", "oi eu quero uma suite para 2 adultos dia 01/04/2027 a 08/05/2027", now.Add(time.Minute))
	if strings.Join(inputs, ",") != "orçamento,01/04/2027,08/05/2027,1,2,0" {
		t.Fatalf("campos explícitos não foram reaproveitados: %v", inputs)
	}
	if strings.Contains(r.Text, "crianças") {
		t.Fatalf("comando único não deveria repetir pergunta: %+v", r)
	}
}

func TestNaturalBudgetPrefillsChildAgeFromFirstRequest(t *testing.T) {
	inputs := []string{}
	s := fixture(t, func(_ context.Context, _, _, text string) (QuoteReply, error) {
		inputs = append(inputs, text)
		if text == "2" && len(inputs) == 7 {
			return QuoteReply{Text: "Escolha uma categoria", Active: false}, nil
		}
		return QuoteReply{Text: "próxima etapa", Active: true}, nil
	})
	s.SetAssistant(func(_ context.Context, req DialogueRequest) (DialogueAnswer, error) {
		values := map[string]string{
			"TRIAGE":                     "orçamento",
			"PUBLIC_QUOTE_CHECKIN":       "04/01/2027",
			"PUBLIC_QUOTE_CHECKOUT":      "06/01/2027",
			"PUBLIC_QUOTE_ROOMS":         "1",
			"PUBLIC_QUOTE_ROOM_ADULTS":   "2",
			"PUBLIC_QUOTE_ROOM_CHILDREN": "1",
			"PUBLIC_QUOTE_ROOM_AGES":     "2",
		}
		value := values[req.Step]
		return DialogueAnswer{Value: value, Understood: value != ""}, nil
	})
	configure(t, s, Config{Mode: Public})
	now := time.Now()
	handle(t, s, "age-prefill-1", "oi", now)
	r := handle(t, s, "age-prefill-2", "oi quero uma suite do dia 04/1/2027 a 06/01/2027 2 adultos e 1 criança de 02 anos", now.Add(time.Minute))
	if strings.Join(inputs, ",") != "orçamento,04/01/2027,06/01/2027,1,2,1,02" {
		t.Fatalf("idade explícita não foi reaproveitada: %v", inputs)
	}
	if strings.Contains(strings.ToLower(r.Text), "idade") {
		t.Fatalf("o fluxo repetiu a pergunta da idade: %+v", r)
	}
}

func TestConcurrentDuplicateIsHandledOnce(t *testing.T) {
	s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) { return QuoteReply{}, nil })
	configure(t, s, Config{Mode: Public})
	var wg sync.WaitGroup
	replies := make(chan Reply, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, _ := s.Handle(context.Background(), Input{Account: "a", Contact: "g", MessageID: "same", Text: "oi"})
			replies <- r
		}()
	}
	wg.Wait()
	close(replies)
	n := 0
	for r := range replies {
		if r.Text != "" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("sent %d replies", n)
	}
}

func TestConfigurationDefaultsAndValidation(t *testing.T) {
	s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) { return QuoteReply{}, nil })
	cfg, err := s.Configuration(context.Background(), "a")
	if err != nil || cfg.GroupPhone != defaultGroupPhone {
		t.Fatal(cfg, err)
	}
	if err = s.Configure(context.Background(), "a", Config{Mode: Public, GroupPhone: "123"}); err == nil {
		t.Fatal("invalid group phone accepted")
	}
}

func TestExitClosesQuoteAndNextMessageStartsFreshTriage(t *testing.T) {
	cancelled := false
	s := fixture(t, func(_ context.Context, _, _, text string) (QuoteReply, error) {
		if text == "cancelar" {
			cancelled = true
			return QuoteReply{}, nil
		}
		return QuoteReply{Text: "etapa ativa", Active: true}, nil
	})
	configure(t, s, Config{Mode: Public})
	now := time.Now()
	handle(t, s, "1", "oi", now)
	handle(t, s, "2", "1", now.Add(time.Minute))
	r := handle(t, s, "3", "sair", now.Add(2*time.Minute))
	if !cancelled || !strings.Contains(r.Text, "encerrado") {
		t.Fatal(cancelled, r)
	}
	r = handle(t, s, "4", "oi", now.Add(3*time.Minute))
	if !strings.Contains(r.Text, greeting) {
		t.Fatal(r)
	}
}

func TestMultiRoomCategoriesAreSelectedPerRoomBeforePreReservation(t *testing.T) {
	first := []omnibees.Category{{Key: "triplo", Name: "Quarto Triplo"}}
	second := []omnibees.Category{{Key: "quadruplo", Name: "Quarto Quádruplo"}}
	s := fixture(t, func(_ context.Context, _, _, text string) (QuoteReply, error) {
		if text == "orçamento" {
			return QuoteReply{Text: "quantos quartos", Active: true}, nil
		}
		return QuoteReply{Categories: append(first, second...), Plan: &QuotePlan{CheckIn: "10/10/2026", CheckOut: "12/10/2026", Rooms: []QuoteRoom{{Adults: 2, Ages: []int{3}, Categories: first}, {Adults: 3, Categories: second}}}}, nil
	})
	configure(t, s, Config{Mode: Public, FinalMessage1: "mensagem um", FinalMessage2: "mensagem dois", FinalMessage3: "envie o comprovante"})
	now := time.Now()
	handle(t, s, "m1", "oi", now)
	handle(t, s, "m2", "1", now.Add(time.Minute))
	r := handle(t, s, "m3", "fim", now.Add(2*time.Minute))
	if len(r.AfterCatalog) != 2 || r.AfterCatalog[0] != "mensagem um" || r.AfterCatalog[1] != "mensagem dois" {
		t.Fatal(r.AfterCatalog)
	}
	if !strings.Contains(r.SelectionPrompt, "Quarto 1 de 2") || !strings.Contains(r.SelectionPrompt, "Quarto Triplo") {
		t.Fatal(r)
	}
	r = handle(t, s, "m4", "1", now.Add(3*time.Minute))
	if r.PreReservation != nil || !strings.Contains(r.Text, "Quarto 2 de 2") || !strings.Contains(r.Text, "Quarto Quádruplo") {
		t.Fatal(r)
	}
	r = handle(t, s, "m5", "1", now.Add(4*time.Minute))
	if r.PreReservation != nil || r.AfterSelection != "envie o comprovante" {
		t.Fatal(r)
	}
	pending, err := s.PendingPreReservation(context.Background(), "a", "guest")
	if err != nil || pending == nil || len(pending.Categories) != 2 || pending.Categories[1].Key != "quadruplo" || len(pending.Rooms) != 2 || pending.Rooms[0].Adults != 2 || len(pending.Rooms[0].Ages) != 1 {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
}

func TestCategorySelectionPromptIncludesVerifiedScarcityNotice(t *testing.T) {
	text := categorySelectionPrompt([]omnibees.Category{{Name: "Suíte interna", TotalCents: 120000, AvailabilityNotice: "Resta apenas 1 quarto!"}})
	if !strings.Contains(text, "⚠️ Resta apenas 1 quarto!") {
		t.Fatalf("aviso ausente do atendimento: %s", text)
	}
}

func TestAudioImmediatelyHandsOffAndPausesAutomation(t *testing.T) {
	s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) { return QuoteReply{}, nil })
	configure(t, s, Config{Mode: Public})
	now := time.Now()
	r, err := s.Handle(context.Background(), Input{Account: "a", Contact: "guest", MessageID: "audio-1", Audio: true, Now: now})
	if err != nil || !r.Handled || !r.Handoff || !strings.Contains(r.Text, "Recebi seu áudio") {
		t.Fatalf("reply=%#v err=%v", r, err)
	}
	r, err = s.Handle(context.Background(), Input{Account: "a", Contact: "guest", MessageID: "text-after-audio", Text: "oi", Now: now.Add(time.Minute)})
	if err != nil || !r.Handled || r.Text != "" {
		t.Fatalf("paused reply=%#v err=%v", r, err)
	}
}

package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/database"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewEditsBeforeSearch(t *testing.T) {
	a, _ := testApp(t)
	var calls []omnibees.Search
	notices := 0
	ctx := commercial.WithSearchNotice(context.Background(), func(string) error { notices++; return nil })
	fetch := func(_ context.Context, s omnibees.Search) (omnibees.Result, error) {
		calls = append(calls, s)
		return omnibees.Result{Text: "valor", Categories: []omnibees.Category{{Key: "interna", SourceKey: "quadruplo", Name: "Suíte interna", TotalCents: 15000}}}, nil
	}
	send := func(text string) commercial.QuoteReply {
		t.Helper()
		r, e := a.publicQuote(ctx, "a", "g", text, fetch)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	for _, msg := range []string{"orçamento", "10/12/2099", "12/12/2099", "2", "2", "2", "4, 7", "1", "0"} {
		send(msg)
	}
	for _, step := range [][2]string{
		{"resumo", "Diárias: 2"}, {"não", "corrigir"}, {"mudar a saída para dia 09", "posterior"}, {"sim", "correção"}, {"dia 14", "Diárias: 4"},
		{"quarto 2, 3 adultos", "Quarto 2: 3 adulto"}, {"quarto 1, 5 adultos", "5 pessoas"}, {"voltar", "Quarto 1: 2 adulto"},
		{"quarto 1, crianças", "valor"}, {"1", "idade"}, {"18", "17"}, {"6", "6 ano"}, {"mais um quarto", "Quarto 3"}, {"2", "crianças"}, {"0", "Quartos: 3"}, {"2 quartos", "Quartos: 2"},
	} {
		r := send(step[0])
		if !r.Active || !strings.Contains(r.Text, step[1]) {
			t.Fatalf("%q: %s", step[0], r.Text)
		}
	}
	if len(calls) != 0 || notices != 0 {
		t.Fatal("consultou sem consentimento")
	}
	r := send("sim")
	if len(calls) != 2 || calls[0].CheckOut.Day() != 14 || calls[0].Adults != 2 || fmt.Sprint(calls[0].Ages) != "[6]" || calls[1].Adults != 3 || r.Active || notices != 0 {
		t.Fatal(calls, r, notices)
	}
	send("sim")
	if len(calls) != 2 {
		t.Fatal("consulta repetida")
	}
}
func TestReviewPartialFailureKeepsData(t *testing.T) {
	a, _ := testApp(t)
	broken := true
	attempts := 0
	fetch := func(_ context.Context, s omnibees.Search) (omnibees.Result, error) {
		if s.Adults == 3 && broken {
			attempts++
			return omnibees.Result{}, errors.New("offline")
		}
		return omnibees.Result{Text: "valor", Categories: []omnibees.Category{{Key: "interna", SourceKey: "quadruplo", Name: "Suíte interna", TotalCents: 15000}}}, nil
	}
	var r commercial.QuoteReply
	for _, msg := range []string{"orçamento", "10/12/2099", "12/12/2099", "2", "2", "0", "3", "0", "sim"} {
		var e error
		r, e = a.publicQuote(context.Background(), "a", "g", msg, fetch)
		if e != nil {
			t.Fatal(e)
		}
	}
	if !r.Active || r.Plan != nil || len(r.Categories) > 0 || len(r.Messages) > 0 || attempts != 2 || !strings.Contains(r.Text, "Quarto 2") {
		t.Fatal(r)
	}
	broken = false
	r, e := a.publicQuote(context.Background(), "a", "g", "tentar novamente", fetch)
	if e != nil || r.Plan == nil || len(r.Plan.Rooms) != 2 {
		t.Fatal(e, r)
	}
}

func TestReviewCommercialRoundTrip(t *testing.T) {
	a, _ := testApp(t)
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "commercial.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	fetch := func(_ context.Context, q omnibees.Search) (omnibees.Result, error) {
		calls++
		if q.Adults != 2 || fmt.Sprint(q.Ages) != "[5]" {
			t.Fatal(q)
		}
		return omnibees.Result{Text: "Total: R$ 150,00", Categories: []omnibees.Category{{Key: "interna", SourceKey: "quadruplo", Name: "Suíte interna", TotalCents: 15000}}}, nil
	}
	svc, err := commercial.New(ctx, db, func(ctx context.Context, account, contact, body string) (commercial.QuoteReply, error) {
		return a.publicQuote(ctx, account, contact, body, fetch)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Configure(ctx, "hotel", commercial.Config{Mode: commercial.Public, FinalMessage1: "Condições"}); err != nil {
		t.Fatal(err)
	}
	seq := 0
	send := func(body string) commercial.Reply {
		t.Helper()
		seq++
		r, e := svc.Handle(ctx, commercial.Input{Account: "hotel", Contact: "guest", MessageID: fmt.Sprint(seq), Now: time.Now(), Text: body})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	send("orçamento")
	send("10/12/2099 a 12/12/2099")
	send("1")
	r := send("2 adultos e 1 criança de 5 anos")
	if calls != 0 || !strings.Contains(r.Text, "Confira sua hospedagem") {
		t.Fatal(r)
	}
	if v := send("Tem café da manhã?"); !strings.Contains(v.Text, r.Text) {
		t.Fatal(v)
	}
	if v := send("sim"); calls != 1 || len(v.AfterCatalog) != 1 || !strings.Contains(v.SelectionPrompt, "Suíte") || len(v.Messages) != 1 {
		t.Fatal(v, calls)
	}
	if v := send("achei caro"); !strings.Contains(v.Text, "150,00") {
		t.Fatal(v)
	}
	if v := send("quero mudar a saída para dia 14"); calls != 1 || !strings.Contains(v.Text, "Diárias: 4") {
		t.Fatal(v)
	}
	if v := send("sim"); calls != 2 || !strings.Contains(v.Text, "14/12/2099") {
		t.Fatal(v)
	}
}

func TestMinimumPackageRequiresNewReviewOnDateChange(t *testing.T) {
	a, _ := testApp(t)
	calls := 0
	fetch := func(_ context.Context, s omnibees.Search) (omnibees.Result, error) {
		calls++
		if calls == 1 {
			return omnibees.Result{}, &omnibees.StayIssue{Minimum: 4, SuggestedIn: s.CheckIn, SuggestedOut: s.CheckIn.AddDate(0, 0, 4)}
		}
		return omnibees.Result{Categories: []omnibees.Category{{Key: "interna", SourceKey: "quadruplo", Name: "Suíte interna", TotalCents: 15000}}}, nil
	}
	send := func(body string) commercial.QuoteReply {
		r, e := a.publicQuote(context.Background(), "a", "g", body, fetch)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	for _, m := range []string{"orçamento", "30/12/2099", "04/01/2100", "1", "2", "0"} {
		send(m)
	}
	if r := send("alterar saída para 01/01/2100"); calls != 0 || !strings.Contains(r.Text, "Diárias: 2") {
		t.Fatal(r)
	}
	if r := send("sim"); calls != 1 || !strings.Contains(r.Text, "4 noites") {
		t.Fatal(r)
	}
	if r := send("alterar saída para 04/01/2100"); calls != 1 || !strings.Contains(r.Text, "Diárias: 5") {
		t.Fatal(r)
	}
	if r := send("confirmo"); calls != 2 || r.Plan == nil {
		t.Fatal(r)
	}
}

func TestGroupReviewCorrectionNoEarlyForward(t *testing.T) {
	a, _ := testApp(t)
	for _, m := range []string{"orçamento", "10/12/2099", "12/12/2099", "7", "15", "0", "corrigir", "adultos", "18", "confirmar"} {
		r, e := a.publicQuote(context.Background(), "a", "grupo", m, nil)
		if e != nil {
			t.Fatal(e)
		}
		if m != "confirmar" && r.GroupRequest != "" {
			t.Fatal("premature forwarding")
		}
		if m == "confirmar" && !strings.Contains(r.GroupRequest, "Adultos: 18") {
			t.Fatal(r)
		}
	}
}

func TestWhatsAppDatePair(t *testing.T) {
	ctx := context.Background()
	a, _ := testApp(t)
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "dates.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc, err := commercial.New(ctx, db, a.PublicQuote)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Configure(ctx, "hotel", commercial.Config{Mode: commercial.Public}); err != nil {
		t.Fatal(err)
	}
	svc.SetAssistant(func(context.Context, commercial.DialogueRequest) (commercial.DialogueAnswer, error) {
		return commercial.DialogueAnswer{Text: "Qual a data de check-out?", Value: "31/12/2099", Understood: true}, nil
	})
	pair := "31/12/2026/ 03/01/2027"
	dates := reviewDate.FindAllString(pair, -1)
	if len(dates) != 2 {
		t.Fatal(dates)
	}
	in, _ := parseQuoteDate(dates[0])
	out, _ := parseQuoteDate(dates[1])
	if !strings.Contains(stayDates(in, out), "*3 diárias*") {
		t.Fatal(dates)
	}
	// Keep the live validation of past dates when running this test after 2026.
	if !publicCheckInAllowed(in, time.Now()) {
		pair = "31/12/2099/ 03/01/2100"
	}
	for i, steps := range [][]string{{pair}, {"orçamento", pair}, {"orçamento", "31/12/2099", "31/12/2099", pair}, {"oi", pair}} {
		for j, body := range steps {
			r, e := svc.Handle(ctx, commercial.Input{Account: "hotel", Contact: fmt.Sprint(i), MessageID: fmt.Sprintf("%d-%d", i, j), Text: body, Now: time.Now()})
			if e != nil {
				t.Fatal(e)
			}
			if body == "orçamento" && (!strings.Contains(r.Text, "*chegada*") || !strings.Contains(r.Text, "*saída*")) {
				t.Fatal(r.Text)
			}
			if body == "31/12/2099" && (!strings.Contains(r.Text, "*saída*") || strings.Contains(r.Text, "check-out")) {
				t.Fatal(r.Text)
			}
			if body == pair && (!strings.Contains(r.Text, "*3 diárias*") || !strings.Contains(r.Text, "*quartos*") || !strings.Contains(r.Text, "*Saída:* 03/01/")) {
				t.Fatalf("%d %s", i, r.Text)
			}
		}
	}
}

func TestTwoSuitePolicy(t *testing.T) {
	for _, mode := range []string{"valid", "invalid", "offline", "ambiguous"} {
		t.Run(mode, func(t *testing.T) {
			a, _ := testApp(t)
			var ages []int
			fetch := func(_ context.Context, s omnibees.Search) (omnibees.Result, error) {
				if mode == "offline" {
					return omnibees.Result{}, errors.New("offline")
				}
				ages = append(ages, s.Ages...)
				price := 15000
				if mode == "invalid" {
					price = 0
				}
				return omnibees.Result{Text: "INVENTED", Categories: []omnibees.Category{{Key: "interna", SourceKey: "triplo", Name: "Suíte interna", TotalCents: int64(price)}}}, nil
			}
			send := func(msg string) commercial.QuoteReply {
				r, err := a.publicQuote(context.Background(), "a", "g", msg, fetch)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			send("orçamento")
			if mode == "ambiguous" {
				for _, v := range []string{"10/12/2099", "12/12/2099", "1", "2", "2", "2, 3"} {
					send(v)
				}
			} else {
				send("Duas suítes casal\nUm casal xm filho de 2 anos\nOutra casal filho de 07 anos")
				review := send("05 a 10 de fevereiro de 2099")
				if strings.Count(review.Text, "1 cortesia infantil") != 2 {
					t.Fatal(review.Text)
				}
			}
			r := send("sim")
			if mode == "offline" && !r.Handoff {
				r = send("tentar novamente")
			}
			if mode == "valid" {
				if r.Handoff || fmt.Sprint(ages) != "[2 7]" || strings.Contains(fmt.Sprint(r), "INVENTED") || r.Active {
					t.Fatal(ages, r)
				}
			} else if !r.Handoff || len(r.Categories) > 0 || (mode == "ambiguous" && len(ages) > 0) {
				t.Fatal(ages, r)
			}
		})
	}
}

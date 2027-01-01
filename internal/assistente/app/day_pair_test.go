package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/database"
)

func TestDayPairCommercial(t *testing.T) {
	a, _ := testApp(t)
	ctx := context.Background()
	db, e := database.Open(ctx, filepath.Join(t.TempDir(), "days.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	svc, e := commercial.New(ctx, db, func(ctx context.Context, account, guest, msg string) (commercial.QuoteReply, error) {
		return a.publicQuote(ctx, account, guest, msg, nil)
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = svc.Configure(ctx, "hotel", commercial.Config{Mode: commercial.Public}); e != nil {
		t.Fatal(e)
	}
	assist := func(ctx context.Context, r commercial.DialogueRequest) (commercial.DialogueAnswer, error) {
		if r.Task == "interpret" {
			t.Errorf("unexpected one-field interpretation %v", r.Step)
		}
		return commercial.DialogueAnswer{Understood: true, Value: "11/01/2099"}, nil
	}
	a.EnableGuestAssistant(assist)
	svc.SetAssistant(assist)
	answers := []string{"08/01/99", "janeiro de 2099", "01/2099", "08/01/2099 a 11/01/2099"}
	if jan, _ := parseQuoteDate("08/01/2027"); publicCheckInAllowed(jan, time.Now()) {
		answers = append(answers, "08/01/27")
	}
	for i, answer := range answers {
		send := func(body string) string {
			r, e := svc.Handle(ctx, commercial.Input{Account: "hotel", Contact: fmt.Sprint(i), MessageID: fmt.Sprintf("%d-%s", i, body), Now: time.Now(), Text: body})
			if e != nil || r.Handoff || len(r.Categories) > 0 {
				t.Fatal(e, r)
			}
			return r.Text
		}
		send("Oi")
		msg := send("Chegada : 08\nSaída 11\n2m1 casal e 1 criança de 11 anos")
		if !strings.Contains(msg, "mês") || !strings.Contains(msg, "dia 08") || !strings.Contains(msg, "dia 11") || strings.Contains(msg, "Diárias") {
			t.Fatal(msg)
		}
		msg = send(answer)
		year := "2099"
		if answer == "08/01/27" {
			year = "2027"
		}
		for _, want := range []string{"08/01/" + year, "11/01/" + year, "Diárias: 3", "2 adultos", "1 criança", "11 anos"} {
			if !strings.Contains(msg, want) {
				t.Fatal(answer, msg)
			}
		}
	}
}

func TestDayPairRepairsWrongReview(t *testing.T) {
	a, _ := testApp(t)
	send := func(m string) string {
		r, e := a.publicQuote(context.Background(), "a", "g", m, nil)
		if e != nil || !r.Active {
			t.Fatal(r, e)
		}
		return r.Text
	}
	send("orçamento")
	if r := send("11/01/2099 a 08/11/2099 para um casal e 1 criança de 11 anos"); !strings.Contains(r, "301") {
		t.Fatal(r)
	}
	for _, m := range []string{"Você ta trocando, chegada 08 e saída 11", "sim", "08/13/99"} {
		r := send(m)
		if strings.Contains(r, "301") || strings.Contains(r, "Confira sua hospedagem") {
			t.Fatal(r)
		}
	}
	if r := send("08/01/99"); !strings.Contains(r, "Diárias: 3") || !strings.Contains(r, "11 anos") {
		t.Fatal(r)
	}
	if r := send("Saída 14/01/99 e entrada 09/01/99"); !strings.Contains(r, "Diárias: 5") {
		t.Fatal(r)
	}
}

func TestLabeledPeriod(t *testing.T) {
	for _, tc := range [][2]string{
		{"chegada 08 e saída 11 de janeiro de 2099", "08/01/2099 a 11/01/2099"},
		{"Saída 11/01/99 e entrada 08", "08/01/2099 a 11/01/2099"},
		{"entrada 31/12/99 saída 03/01/2100", "31/12/2099 a 03/01/2100"},
		{"chegada 31 e saída 03", ""},
		{"chegada 30 saída 31 de fevereiro de 2099", ""},
	} {
		var p publicQuotePayload
		got, q := p.resolveDays(tc[0], false)
		if tc[1] == "" && q == "" || tc[1] != "" && (!strings.HasPrefix(got, tc[1]) || q != "") {
			t.Fatal(tc, got, q)
		}
	}
	if commercial.ExpandYears("08/01/27") != "08/01/2027" {
		t.Fatal("short year")
	}
}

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
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
)

func replayGuest(t *testing.T, fetch fetchRooms) func(string) commercial.Reply {
	t.Helper()
	ctx := context.Background()
	a, _ := testApp(t)
	db, e := database.Open(ctx, filepath.Join(t.TempDir(), "replay.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	svc, e := commercial.New(ctx, db, func(ctx context.Context, account, user, text string) (commercial.QuoteReply, error) {
		return a.publicQuote(ctx, account, user, text, fetch)
	})
	if e != nil {
		t.Fatal(e)
	}
	if err := svc.Configure(ctx, "hotel", commercial.Config{Mode: commercial.Public, FinalMessage1: "POLÍTICA DE CANCELAMENTO"}); err != nil {
		t.Fatal(err)
	}
	i := 0
	return func(m string) commercial.Reply {
		t.Helper()
		i++
		r, e := svc.Handle(ctx, commercial.Input{Account: "hotel", Contact: "guest", MessageID: fmt.Sprint(i), Text: m, Now: time.Now().Add(time.Duration(i) * time.Second)})
		if e != nil {
			t.Fatal(e)
		}
		t.Log(m, "=>", r.Text)
		return r
	}
}

func replayRate(ctx context.Context, s omnibees.Search) (omnibees.Result, error) {
	return omnibees.Result{Categories: omnibees.Categories(s, map[string]int64{"Quarto Quadruplo Deluxe com Varanda": 104488, "Quarto Quadruplo Deluxe com Varanda e Vista Mar": 123601})}, nil
}

func TestReplayTwoFamilies(t *testing.T) {
	calls := 0
	send := replayGuest(t, func(ctx context.Context, s omnibees.Search) (omnibees.Result, error) {
		calls++
		if s.Adults+len(s.Ages) > 4 {
			return omnibees.Result{}, &omnibees.StayIssue{Unavailable: true}
		}
		return replayRate(ctx, s)
	})
	send("Boa tarde tudo bem?")
	send("Nao conseguimos fechar a data vista antes")
	send("Mas queremos ir em 14/01 a 17/01")
	for _, msg := range []string{"1 quarto para 1 casal e 3 filhos (7, 5 e 1 ano)\n1 quarto para 1 adulto e 1 criança de 11 anos", "Os quartos deluxe", "Quarto 1: 2 adultos e 3 crianças (7, 5 e 1 ano)", "Quarto 2:\n1 adulto e 1 criança de 11 anos"} {
		r := send(msg)
		if !strings.Contains(r.Text, "Quarto 2: 1 adulto, 1 criança (11 anos)") || !strings.Contains(r.Text, "7 anos, 5 anos, 1 ano") || calls != 0 {
			t.Fatal(r)
		}
	}
	if r := send("Sim"); len(r.Messages) != 0 || !strings.Contains(r.Text, "Deluxe") {
		t.Fatal(r)
	}
	if r := send("Tentar novamente com 2 crianças (5 e 7 anos)"); !strings.Contains(r.Text, "5 anos, 7 anos") || !strings.Contains(r.Text, "11 anos") || !strings.Contains(r.Text, "Deluxe") {
		t.Fatal(r)
	}
	if r := send("sim"); len(r.Messages) != 2 || len(r.Categories) == 0 {
		t.Fatal(r)
	}
}
func TestReplayGroup(t *testing.T) {
	var seen []string
	send := replayGuest(t, func(ctx context.Context, s omnibees.Search) (omnibees.Result, error) {
		seen = append(seen, fmt.Sprint(s.Adults, s.Ages))
		return replayRate(ctx, s)
	})
	send("Boa noite")
	if r := send("02/01entrada\n03/01saida"); !strings.Contains(r.Text, "02/01/") || !strings.Contains(r.Text, "03/01/") {
		t.Fatal(r)
	}
	for _, m := range []string{"6 adulto e uma criança", "Chegada dia 02", "Dia 03", "Saida", "Pode ser um quarto", "1 criança e 5 adulto pro mesmo quarto", "Criança de 7 ano"} {
		if r := send(m); r.Handoff || len(seen) > 0 {
			t.Fatal(r)
		}
	}
	if r := send("6 adultos"); !strings.Contains(r.Text, "consultar") {
		t.Fatal(r)
	}
	r := send("sim")
	if len(seen) != 2 || !strings.Contains(r.Text, "Quarto 1: 3 adultos, 1 criança (7 anos)") || !strings.Contains(r.Text, "Quarto 2: 3 adultos, sem crianças") || len(r.Categories) > 0 {
		t.Fatal(seen, r)
	}
	if r := send("sim"); len(r.Messages) != 2 {
		t.Fatal(r)
	}
}
func TestReplayPreference(t *testing.T) {
	send := replayGuest(t, replayRate)
	send("10/02/2099 a 12/02/2099 só um casal")
	if r := send("sim"); len(r.Categories) != 2 {
		t.Fatal(r)
	}
	if r := send("Quero algo mais simples sem varanda"); !strings.Contains(r.Text, "sem varanda") || strings.Contains(r.Text, "Escolha uma categoria") {
		t.Fatal(r)
	}
	if r := send("Na parte de baixo"); !r.Handoff || !strings.Contains(r.Text, "térreo") {
		t.Fatal(r)
	}
	if r := send("1"); r.Text != "" {
		t.Fatal(r)
	}
}

func TestReplaySplitFailure(t *testing.T) {
	calls := 0
	send := replayGuest(t, func(ctx context.Context, s omnibees.Search) (omnibees.Result, error) {
		calls++
		if calls == 2 {
			return omnibees.Result{}, context.DeadlineExceeded
		}
		return replayRate(ctx, s)
	})
	send("Boa noite")
	send("6 adulto e uma criança")
	send("02/01entrada\n03/01saida")
	send("Criança de 7 ano")
	if r := send("sim"); !r.Handoff || calls != 2 || len(r.Messages) > 0 {
		t.Fatal(calls, r)
	}
}

func TestReplaySplitAdultsOnly(t *testing.T) {
	send := replayGuest(t, replayRate)
	send("10/02/2099 a 12/02/2099")
	send("6 adultos")
	if r := send("não"); r.Handoff || !strings.Contains(r.Text, "dividir") {
		t.Fatal(r)
	}
}

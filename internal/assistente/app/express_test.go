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

func TestExpressThroughCommercial(t *testing.T) {
	a, _ := testApp(t)
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "express.db"))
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
	const period = "10/02/2099 a 15/02/2099"
	for i, tc := range []struct {
		messages []string
		want     string
	}{
		{[]string{"Duas suítes casal\nUm casal xm filho de 2 anos\nOutra casal filho de 07 anos", "05 a 10 de fevereiro de 2099"}, "Quarto 2: 2 adultos, 1 criança (7 anos)"},
		{[]string{"Olá", "Bom dia", "Boa tarde", "Tem quartos disponíveis para hoje saída amanhã ? Casal?", "não"}, "2 adultos, sem crianças"},
		{[]string{"Olá", "Tem quartos disponíveis para hoje saída amanhã ?", "Casal?", "não"}, "Diárias: 1"},
		{[]string{"Olá", "Casal?", "Entrada hoje", "Saída amanhã", "não"}, "2 adultos, sem crianças"},
		{[]string{"Entrada hoje", "Saída amanhã"}, "1 diária"},
		{[]string{"hoje até amanhã só um casal"}, "Diárias: 1"},
		{[]string{period + "\n1 quarto com 1 cama de casal e 1 de solteiro para 1 casal e 2 crianças\nCriança 1: 8 anos\nCriança 2: 1 ano e 8 meses (dorme na cama conosco)"}, "2 adultos, 2 crianças (8 anos, 1 ano)"},
		{[]string{period + " um casal e duas crianças de cinco e oito anos"}, "5 anos, 8 anos"},
		{[]string{period + " 2 adultos e um bebê de 8 meses"}, "0 anos"},
		{[]string{commercial.JoinOpening([]string{"Oi", "Bom dia", "Queria um orçamento", "10/02/2099", "15/02/2099", "2 adultos", "uma criança de 5 anos"})}, "5 anos"},
		{[]string{"Oi", "Bom dia", "Tudo bem?", "10/02/2099", "15/02/2099", "só um casal"}, "sem crianças"},
		{[]string{"Oi", "Bom dia", "2 adultos", period, "não"}, "sem crianças"},
		{[]string{period, "2 pessoas", "2", "só nós dois"}, "sem crianças"},
		{[]string{period, "2 adultos", "sim", "2 crianças de 5 e 8 anos"}, "8 anos"},
		{[]string{period, "só um casal", "alterar saída para dia 16"}, "Diárias: 6"},
		{[]string{period, "7 quartos, 16 adultos", "não"}, "Grupo: 16"},
		{[]string{"Queria saber o valor de 10 a 15 de fevereiro para um casal e uma criança de 5 anos"}, "5 anos"},
		{[]string{"Tá tendo quarto disponível?"}, "*chegada*"},
		{[]string{"Tem quarto disponível?", period, "2 adultos, 1 quarto", "não"}, "sem crianças"},
		{[]string{period, "só um casal"}, "sem crianças"},
		{[]string{"orçamento para um casal", period, "sim", "duas", "5 e 8 anos"}, "8 anos"},
		{[]string{period, "2 adultos", "sim, uma menina de 6 anos"}, "6 anos"},
		{[]string{period, "2 adultos", "sim, duas"}, "*idades*"},
		{[]string{period, "2 adultos", "sim"}, "Quantas"},
		{[]string{commercial.JoinOpening([]string{"Oi", "Bom dia", "Queria um orçamento", "10/02/2099", "15/02/2099", "2 adultos", "uma criança de 5 anos"})}, "5 anos"},
		{[]string{"Oi", "Bom dia", "Tudo bem?", "10/02/2099", "15/02/2099", "só um casal"}, "sem crianças"},
		{[]string{"Oi", "Bom dia", "2 adultos", period, "não"}, "sem crianças"},
		{[]string{"Eu, minha esposa e meu filho de 7 anos", period}, "7 anos"},
		{[]string{"Somos 4 pessoas, sendo duas crianças de 5 e 8.", period}, "8 anos"},
		{[]string{"2 quartos, um casal em cada, sendo um com criança de 6 anos.", period}, "Quarto 2: 2 adultos"},
		{[]string{"Chego dia 10 e vou embora dia 15 de fevereiro", "só um casal"}, "Diárias: 5"},
		{[]string{"2 adultos", "uma criança", "5 anos", period}, "5 anos"},
		{[]string{period, "2 pessoas"}, "*adultos*"},
		{[]string{period, "4 adultos e 2 crianças de 5 e 7 anos"}, "5 pessoas"},
		{[]string{period, "2 adultos", "1 criança de 18 anos"}, "*idade*"},
		{[]string{period, "4 adultos, 2 quartos", "2 adultos sem crianças", "2 adultos e 1 criança de 3 anos"}, "Quarto 2: 2 adulto"},
		{[]string{"31/12/2099/ 03/01, só um casal"}, "03/01/2100"},
		{[]string{period + " para 2 adultos e 2 crianças de 4 e 7 anos"}, "7 anos"},
	} {
		var r commercial.Reply
		for j, m := range tc.messages {
			r, err = svc.Handle(ctx, commercial.Input{Account: "hotel", Contact: fmt.Sprint(i), MessageID: fmt.Sprintf("%d-%d", i, j), Text: m, Now: time.Now()})
			if err != nil || len(r.Categories) > 0 {
				t.Fatal(m, r, err)
			}
		}
		if !strings.Contains(r.Text, tc.want) {
			t.Errorf("%v -> %s", tc.messages, r.Text)
		}
	}
}
func TestExpressAges(t *testing.T) {
	for s, want := range map[string]string{"um bebê de 8 meses": "[0]", "gêmeos de 4 anos": "[4 4]", "2 crianças de 6 anos": "[6 6]", "uma de 5 e outra de 9": "[5 9]", "tenho dois filhos de 5 e 8": "[5 8]", "2 de 5 e 8 anos": "[5 8]", "sim, uma menina de 6 anos": "[6]"} {
		n, ages := childInput(words(s), true)
		if n != len(ages) || fmt.Sprint(ages) != want {
			t.Errorf("%s -> %d %v", s, n, ages)
		}
	}
}

func TestTwoSuitesAndTwoAges(t *testing.T) {
	ctx := context.Background()
	a, _ := testApp(t)
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "suites.db"))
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
	for i, tc := range []struct {
		start   []string
		answers []string
		want    []string
	}{
		{[]string{"05/02/2099 a 10/02/2099 um casal", "Duas suítes casal\nUm casal xm filho de 2 anos", "1"}, []string{"uma em cada", "outro casal"}, []string{"Quartos: 2", "Quarto 1: 2 adultos, 1 criança (2 anos)", "Quarto 2: 2 adultos, 1 criança (7 anos)"}},
		{[]string{"05/02/2099 a 10/02/2099 2 adultos", "1"}, []string{"juntas"}, []string{"Quartos: 1", "2 crianças (2 anos, 7 anos)"}},
		{[]string{"Duas suítes casal", "05/02/2099 a 10/02/2099", "um casal", "1"}, []string{"uma em cada quarto", "1"}, []string{"Quartos: 2", "Quarto 2: 1 adulto, 1 criança (7 anos)"}},
	} {
		var reply commercial.Reply
		j := 0
		send := func(m string) {
			j++
			reply, err = svc.Handle(ctx, commercial.Input{Account: "hotel", Contact: fmt.Sprint(i), MessageID: fmt.Sprint(j), Text: m, Now: time.Now()})
			if err != nil || reply.Handoff || len(reply.Messages) > 0 {
				t.Fatal(m, reply, err)
			}
			if m == "Duas suítes casal" && strings.Contains(reply.Text, "setor de reservas") {
				t.Fatal("suítes ignoradas")
			}
		}
		for _, m := range tc.start {
			send(m)
		}
		send("Uma criança de 02 anos outra de 07 anos")
		if !strings.Contains(reply.Text, "uma em cada") {
			t.Errorf("missing clarification: %s", reply.Text)
			continue
		}
		send("sim")
		if !strings.Contains(reply.Text, "uma em cada") {
			t.Fatal(reply.Text)
		}
		for _, m := range tc.answers {
			send(m)
		}
		for _, want := range append(tc.want, "Diárias: 5", "Posso consultar") {
			if !strings.Contains(reply.Text, want) {
				t.Errorf("missing %q in %s", want, reply.Text)
			}
		}
	}
}

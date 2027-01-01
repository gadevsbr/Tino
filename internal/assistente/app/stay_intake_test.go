package app

import (
	"context"
	"strings"
	"testing"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
)

func TestStayIntake(t *testing.T) {
	const dates = "10/02/2099 a 15/02/2099"
	for _, tc := range []struct {
		name     string
		messages []string
		want     []string
	}{
		{"total", []string{dates + " Somos 4 pessoas, sendo duas crianças de 5 e 8."}, []string{"Confira", "2 adultos", "5 anos", "8 anos"}},
		{"family", []string{"Eu, minha esposa e meu filho de 7 anos.", dates}, []string{"Confira", "2 adultos", "7 anos"}},
		{"couples", []string{dates, "2 quartos, um casal em cada, sendo um com criança de 6 anos."}, []string{"Quarto 1: 2 adultos", "6 anos", "Quarto 2: 2 adultos, sem crianças"}},
		{"text dates", []string{"Chego dia 10 e vou embora dia 15 de fevereiro"}, []string{"10/02/", "15/02/", "5 diárias", "adultos"}},
		{"partial", []string{"Somos 4 pessoas, sendo duas crianças", dates, "5 e 8 anos"}, []string{"Confira", "2 adultos", "5 anos", "8 anos"}},
		{"split", []string{"somos 4 pessoas", "sendo duas crianças de 5 e 8", dates}, []string{"Confira", "2 adultos", "5 anos", "8 anos"}},
		{"total after dates", []string{dates, "somos 4 pessoas", "duas crianças de 5 e 8"}, []string{"Confira", "2 adultos", "5 anos", "8 anos"}},
		{"family after room", []string{dates, "1 quarto", "Eu, minha esposa e meu filho de 7 anos."}, []string{"Confira", "2 adultos", "7 anos"}},
		{"order", []string{dates, "uma criança de 6 anos", "2 adultos"}, []string{"Confira", "6 anos"}},
		{"conflict", []string{dates + " para 4 pessoas, 3 adultos e 2 crianças de 5 e 8 anos"}, []string{"Confira a quantidade"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := testApp(t)
			var got string
			for _, m := range append([]string{"orçamento"}, tc.messages...) {
				r, e := a.publicQuote(context.Background(), "a", "g", m, nil)
				if e != nil || !r.Active || r.Plan != nil {
					t.Fatal(r, e)
				}
				got = r.Text
			}
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestJointAIWithPartialRooms(t *testing.T) {
	a, _ := testApp(t)
	calls := 0
	a.EnableGuestAssistant(func(_ context.Context, r commercial.DialogueRequest) (commercial.DialogueAnswer, error) {
		if r.Task != commercial.StayTask {
			t.Fatal(r)
		}
		calls++
		return commercial.StayAnswer(`{"quartos":[{"adultos":2,"criancas":2,"idades":[5]},{"adultos":1,"criancas":0,"idades":[]}]}`)
	})
	send := func(m string) string {
		r, e := a.publicQuote(context.Background(), "a", "g", m, nil)
		if e != nil || r.Plan != nil {
			t.Fatal(e, r)
		}
		return r.Text
	}
	send("orçamento")
	r := send("10/02/2099 a 15/02/2099. 2 quartos. Primeiro quarto eu e meu marido com 2 crianças, uma de 5 anos. Segundo quarto só meu pai.")
	if !strings.Contains(r, "idade") || !strings.Contains(r, "Quarto 1") {
		t.Fatal(r)
	}
	r = send("8")
	if calls != 1 || !strings.Contains(r, "5 anos") || !strings.Contains(r, "8 anos") || !strings.Contains(r, "Quarto 2: 1 adulto") {
		t.Fatal(r, calls)
	}
	r = send("quarto 2, 2 adultos")
	if !strings.Contains(r, "5 anos") || !strings.Contains(r, "Quarto 2: 2 adultos") {
		t.Fatal(r)
	}
}

func TestStayDoesNotUseCountsAsAgesOrInferAdultsFromPeople(t *testing.T) {
	for _, tc := range []struct{ body, answer, want string }{
		{"2 adultos e 1 criança", `{"quartos":[{"adultos":2,"criancas":1,"idades":[2]}]}`, "idade"},
		{"2 pessoas", `{"quartos":[{"adultos":2,"criancas":0}]}`, "adultos"},
		{"2 adultos", `{"quartos":[{"adultos":2,"criancas":0}]}`, "crianças"},
	} {
		a, _ := testApp(t)
		a.EnableGuestAssistant(func(_ context.Context, r commercial.DialogueRequest) (commercial.DialogueAnswer, error) {
			return commercial.StayAnswer(tc.answer)
		})
		a.publicQuote(context.Background(), "a", "g", "orçamento", nil)
		r, e := a.publicQuote(context.Background(), "a", "g", "10/02/2099 a 15/02/2099 "+tc.body, nil)
		if e != nil || strings.Contains(r.Text, "Confira sua hospedagem") || !strings.Contains(r.Text, tc.want) {
			t.Fatal(tc.body, r, e)
		}
	}
}

package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
)

func TestPreQuoteFragments(t *testing.T) {
	const dates = "14/03/2098 a 17/03/2098"
	for _, tc := range []struct{ messages, expect string }{
		{"um casal sem crianças;Chegada 08;Saída 11;janeiro de 2098", "08/01/2098|11/01/2098|2 adultos"},
		{"um casal sem crianças;Chegada dia 30 de junho;saída dia 1 de julho", "30/06/|01/07/|2 adultos"},
		{"De 4 a 7 ou 5 a 8 de março de 2098 1 quarto pra 2 adultos e 1 criança de 7 anos;2", "05/03/2098|08/03/2098|2 adultos, 1 criança (7 anos)"},
		{"um casal sem crianças;De 4 a 7 ou 5 a 8 de março de 2098;1", "04/03/2098|07/03/2098|2 adultos"},
		{"casal e dois filhos;um de 8;outro de 5 anos;" + dates, "2 adultos, 2 crianças (8 anos, 5 anos)"},
		{"casal e dois filhos;um de 8;outro de 5 anos de " + dates, "2 adultos, 2 crianças (8 anos, 5 anos)"},
		{"1 adulto;uma criança;7 anos;" + dates, "1 adulto, 1 criança (7 anos)"},
		{"2 adultos;sim;2 de 4 e 6 anos;" + dates, "2 adultos, 2 crianças (4 anos, 6 anos)"},
		{"1 adulto e 2 crianças;uma de 02 anos outra de 07 anos;" + dates, "1 adulto, 2 crianças (2 anos, 7 anos)"},
		{"1 quarto com 2 adultos e 1 filho de 4 anos;Quarto 2: 1 adulto e um filho de 12 anos;" + dates, "Quarto 1: 2 adultos, 1 criança (4 anos)|Quarto 2: 1 adulto, 1 criança (12 anos)"},
		{"1 casal com bebê de 9 meses numa suíte e outro casal sem filhos na outra;" + dates, "Quarto 1: 2 adultos, 1 criança (0 anos)|Quarto 2: 2 adultos, sem crianças"},
		{dates + ";Uma suíte pra mim e minha filha de 5 e outra pros meus pais", "Quarto 1: 1 adulto, 1 criança (5 anos)|Quarto 2: 2 adultos, sem crianças"},
		{dates + " 1 quarto para 1 casal e 1 filho de 5 anos\n1 quarto para 1 adulto e 1 criança de 11 anos;Vai ser um casal em cada quarto", "Quarto 1: 2 adultos, 1 criança (5 anos)|Quarto 2: 2 adultos, 1 criança (11 anos)"},
		{"6 adulto e uma criança;Pode ser um quarto;1 criança e 5 adulto pro mesmo quarto;Criança de 7 ano;5 adultos;" + dates, "5 adultos e 1 criança|dividir"},
	} {
		t.Run(tc.messages, func(t *testing.T) {
			send := replayGuest(t, replayRate)
			var last string
			for _, m := range strings.Split(tc.messages, ";") {
				r := send(m)
				if r.Handoff || len(r.Messages) > 0 || r.Text == last {
					t.Fatal(r)
				}
				last = r.Text
			}
			for _, want := range strings.Split(tc.expect, "|") {
				if !strings.Contains(last, want) {
					t.Errorf("missing %q in %s", want, last)
				}
			}
		})
	}
}
func TestEarlyTransfer(t *testing.T) {
	for _, m := range []string{"Na parte de baixo", "Preciso de banheiro adaptado", "Quero uma pessoa de verdade", "Me passa pra recepção por favor", "Pode chamar alguém do setor de reservas?", "Não quero falar com robô", "Quero falar com o gerente", "Preciso falar com a equipe agora", "Não tá entendendo, me transfere", "quero dois quartos vizinhos"} {
		send := replayGuest(t, replayRate)
		if r := send(m); !r.Handoff || r.Text == "" {
			t.Errorf("missing handoff %s", m)
		}
		if r := send("oi"); r.Text != "" || r.Handoff {
			t.Fatal(r)
		}
	}
}

func TestPreQuotePriorityCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/prequote.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		ID     int
		Turns  []string
		Signal string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 88 {
		t.Fatal(len(cases))
	}
	for _, tc := range cases {
		t.Run(fmt.Sprint(tc.ID), func(t *testing.T) {
			send := replayGuest(t, replayRate)
			var r commercial.Reply
			for _, m := range tc.Turns {
				previous := r.Text
				r = send(m)
				if r.Text == "" || len(r.Messages) != 0 || len(r.Categories) != 0 || r.Text == previous {
					t.Fatal(r)
				}
				if r.Handoff {
					break
				}
			}
			switch tc.Signal {
			case "Acesso sem repasse", "Pedido humano sem repasse":
				if !r.Handoff || send("oi").Text != "" {
					t.Fatal("transferência não pausou o atendimento")
				}
			case "Escolha de período":
				if !strings.Contains(r.Text, "4/03 a 7/03") || !strings.Contains(r.Text, "5/03 a 8/03") || strings.Contains(r.Text, "Confira sua hospedagem") {
					t.Fatal(r)
				}
			case "Conferir quartos":
				if !strings.Contains(r.Text, "Quartos: 2") || !strings.Contains(r.Text, "Quarto 2:") {
					t.Fatal(r)
				}
			case "Resposta repetida":
				if r.Handoff && tc.ID != 759 {
					t.Fatal(r)
				}
			default:
				t.Fatal(tc.Signal)
			}
		})
	}
}

package app

import (
	"strings"
	"testing"
)

func TestGuestTwoRoomsWithViews(t *testing.T) {
	send := replayGuest(t, replayRate)
	send("Bom dia, tudo bem?")
	r := send("23 a 25 de janeiro.\n2 quartos, sendo 1 com dois adultos e uma criança de 2 anos e outro com dois adultos.\nPreferência pelos quartos reformados de frente para a praia ou o de vista lateral")
	for _, want := range []string{"23/01/", "25/01/", "Quartos: 2", "Quarto 1: 2 adultos, 1 criança (2 anos)", "Quarto 2: 2 adultos, sem crianças", "reformados", "frente para a praia", "vista lateral", "confirmar"} {
		if !strings.Contains(r.Text, want) || len(r.Messages) > 0 || len(r.AfterCatalog) > 0 {
			t.Fatal(r)
		}
	}
	if r = send("sim"); len(r.Messages) != 2 || len(r.AfterCatalog) != 1 || !strings.Contains(r.Text, "vista lateral") {
		t.Fatal(r)
	}
}
func TestGuestExistingReservationPet(t *testing.T) {
	for _, first := range []string{"Olá, bom dia", "10/03/2099 a 12/03/2099 só um casal"} {
		send := replayGuest(t, replayRate)
		send(first)
		r := send("Tenho uma reserva para amanhã e depois, gostaria de saber se é permitido pet")
		if !r.Handoff || !strings.Contains(r.Text, "pet") || strings.Contains(r.Text, "permitido") || len(r.Messages) > 0 {
			t.Fatal(r)
		}
		for _, msg := range []string{"Dia 02 e dia 03", "04", "1 quarto 3 adultos", "Não", "Ta ok"} {
			if r = send(msg); r.Text != "" || r.Handoff || len(r.Messages) > 0 {
				t.Fatal(r)
			}
		}
	}
}
func TestGuestConjoinedDates(t *testing.T) {
	send := replayGuest(t, replayRate)
	send("Olá! Gostaria de fazer um orçamento")
	r := send("Dia 09 e 10 de janeiro")
	if !strings.Contains(r.Text, "09/01/") || !strings.Contains(r.Text, "10/01/") || !strings.Contains(r.Text, "1 diária") {
		t.Fatal(r)
	}
	send("2 adultos")
	r = send("Não")
	if !strings.Contains(r.Text, "Confira sua hospedagem") || len(r.AfterCatalog) != 0 || len(r.Messages) > 0 || len(r.Categories) > 0 || strings.Contains(r.Text, "CANCELAMENTO") {
		t.Fatal(r)
	}
}

func TestGuestReservationRouting(t *testing.T) {
	for _, m := range []string{"Já reservei e vou chegar tarde", "Minha reserva é para dia 03/01", "É permitido pet?"} {
		send := replayGuest(t, replayRate)
		if r := send(m); !r.Handoff || len(r.AfterCatalog) > 0 || len(r.Messages) > 0 {
			t.Fatal(m, r)
		}
	}
	send := replayGuest(t, replayRate)
	if r := send("Não tenho uma reserva, queria orçamento de 10/03/2099 a 12/03/2099"); r.Handoff || !strings.Contains(r.Text, "10/03/2099") {
		t.Fatal(r)
	}
}

func TestGuestSecondRoomIncomplete(t *testing.T) {
	send := replayGuest(t, replayRate)
	r := send("23 a 25 de janeiro. 2 quartos, sendo 1 com dois adultos e outro com dois adultos e uma criança")
	if !strings.Contains(r.Text, "Quarto 2 de 2") || !strings.Contains(r.Text, "idade") {
		t.Fatal(r)
	}
	r = send("5 anos")
	if !strings.Contains(r.Text, "Quarto 2: 2 adultos, 1 criança (5 anos)") {
		t.Fatal(r)
	}
}

func TestGuestTwoCouplesWithPeriod(t *testing.T) {
	send := replayGuest(t, replayRate)
	r := send("Duas suítes casal\nUm casal xm filho de 2 anos\nOutra casal filho de 07 anos de 14/03/2099 a 17/03/2099")
	if !strings.Contains(r.Text, "Quarto 1: 2 adultos, 1 criança (2 anos)") || !strings.Contains(r.Text, "Quarto 2: 2 adultos, 1 criança (7 anos)") {
		t.Fatal(r)
	}
}

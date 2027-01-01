package app

import (
	"context"
	"encoding/json"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"strings"
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/omnibees"
)

func TestArrivalClosureAndMinimum(t *testing.T) {
	for _, tc := range [][3]string{
		{"01/01/2027", "02/01/2027", "02/01/2027 a 04/01/2027"},
		{"01/01/2027", "06/01/2027", "02/01/2027 a 06/01/2027"},
		{"02/01/2027", "03/01/2027", "02/01/2027 a 04/01/2027"},
		{"02/01/2027", "04/01/2027", ""},
		{"28/12/2026", "01/01/2027", ""},
		{"01/01/2028", "03/01/2028", ""},
		{"01/02/2027", "02/02/2027", ""},
	} {
		in, _ := parseQuoteDate(tc[0])
		out, _ := parseQuoteDate(tc[1])
		dates, msg := alternativeStay(in, out)
		if dates != tc[2] || strings.Contains(msg, "Não temos entrada") != (tc[0] == "01/01/2027") {
			t.Fatal(tc, dates, msg)
		}
	}
}
func TestNoSearchUntilCorrectedStayReviewed(t *testing.T) {
	a, _ := testApp(t)
	calls := 0
	fetch := func(_ context.Context, q omnibees.Search) (omnibees.Result, error) {
		calls++
		if q.Adults != 1 || len(q.Ages) != 1 || q.Ages[0] != 13 || q.CheckOut.Sub(q.CheckIn) != 48*time.Hour {
			t.Fatal(q)
		}
		return omnibees.Result{Categories: []omnibees.Category{{Name: "Duplo"}}}, nil
	}
	send := func(s string) string {
		r, e := a.publicQuote(context.Background(), "a", "b", s, fetch)
		if e != nil {
			t.Fatal(e)
		}
		return r.Text
	}
	send("orçamento")
	period := "02/01/2100 a 03/01/2100"
	in, _ := parseQuoteDate("01/01/2027")
	if publicCheckInAllowed(in, time.Now()) {
		period = "01/01/2027 a 02/01/2027"
	}
	if m := send(period + " para 1 adulto e 1 criança de 13 anos"); !strings.Contains(m, "2 diárias") || !strings.Contains(m, "04/01/") {
		t.Fatal(m)
	}
	if m := send("sim"); !strings.Contains(m, "13 anos") || !strings.Contains(m, "Diárias: 2") || calls != 0 {
		t.Fatal(m, calls)
	}
	send("sim")
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestOldPackageConfirmationCannotBypassMinimum(t *testing.T) {
	a, _ := testApp(t)
	ctx := context.Background()
	data, _ := json.Marshal(publicQuotePayload{Rooms: 1, CurrentRoom: 1, RoomData: []publicRoom{{Adults: 1, Ages: []int{13}}}, CheckIn: "02/01/2100", CheckOut: "03/01/2100"})
	for _, step := range []string{"PUBLIC_QUOTE_CONFIRM_PACKAGE", reviewStep} {
		err := a.sessions.Save(ctx, conversation.Session{User: publicQuoteKey("a", step), Type: step, Status: conversation.Active, Payload: string(data)})
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range [][2]string{{"sim", "pacote mínimo"}, {"não", "nova *chegada*"}, {"02/01/2100 a 06/01/2100", "Diárias: 4"}} {
			r, e := a.publicQuote(ctx, "a", step, tc[0], nil)
			if e != nil || !strings.Contains(r.Text, tc[1]) || !strings.Contains(r.Text, "13 anos") {
				t.Fatal(step, r, e)
			}
		}
	}
}

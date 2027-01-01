package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/omnibees"
)

func TestReviewMotorRestriction(t *testing.T) {
	a, _ := testApp(t)
	calls := 0
	fetch := func(_ context.Context, q omnibees.Search) (omnibees.Result, error) {
		calls++
		if q.Adults != 1 || len(q.Ages) != 1 || q.Ages[0] != 13 {
			t.Fatal(q)
		}
		if calls == 1 {
			return omnibees.Result{}, &omnibees.StayIssue{Minimum: 3, SuggestedIn: q.CheckIn, SuggestedOut: q.CheckIn.AddDate(0, 0, 3)}
		}
		if q.CheckOut.Sub(q.CheckIn) != 72*time.Hour {
			t.Fatal(q)
		}
		return omnibees.Result{Categories: []omnibees.Category{{Key: "interna", SourceKey: "quadruplo", Name: "Suíte interna", TotalCents: 15000}}}, nil
	}
	send := func(s string) string {
		r, e := a.publicQuote(context.Background(), "a", "b", s, fetch)
		if e != nil {
			t.Fatal(e)
		}
		return r.Text
	}
	send("orçamento")
	send("06/02/2099 a 07/02/2099 para 1 adulto e 1 criança de 13 anos")
	if m := send("sim"); !strings.Contains(m, "3 noites") || !strings.Contains(m, "09/02/2099") || calls != 1 {
		t.Fatal(m, calls)
	}
	if m := send("sim"); !strings.Contains(m, "13 anos") || !strings.Contains(m, "Diárias: 3") || calls != 1 {
		t.Fatal(m, calls)
	}
	send("sim")
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestCalendarReasonAndCorrections(t *testing.T) {
	for _, test := range []struct {
		err    error
		reason string
	}{
		{&omnibees.StayIssue{ClosedArrival: true}, "*chegada*"},
		{&omnibees.StayIssue{ClosedDeparture: true}, "*saída*"},
		{&omnibees.StayIssue{Unavailable: true}, "Não há disponibilidade"},
		{omnibees.ErrNoPrices, "Não consegui confirmar"},
		{nil, "Não consegui confirmar"},
	} {
		a, _ := testApp(t)
		fetch := func(_ context.Context, q omnibees.Search) (omnibees.Result, error) {
			return omnibees.Result{}, test.err
		}
		for _, s := range []string{"orçamento", "02/01/2100 a 03/01/2100 para só um casal", "sim", "alterar saída para 06/01/2100"} {
			r, e := a.publicQuote(context.Background(), "a", "b", s, fetch)
			if e != nil || r.Plan != nil || !r.Active || s == "sim" && !strings.Contains(r.Text, test.reason) || strings.HasPrefix(s, "alterar") && !strings.Contains(r.Text, "Diárias: 4") {
				t.Fatal(r, e)
			}
		}
	}
}

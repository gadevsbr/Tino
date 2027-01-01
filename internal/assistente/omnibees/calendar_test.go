package omnibees

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type calendarTransport func(*http.Request) (*http.Response, error)

func (f calendarTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEmptyResultsCheckCalendar(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	in := time.Date(2027, 2, 6, 0, 0, 0, 0, time.UTC)
	s, err := NewSearch(in, in.AddDate(0, 0, 1), 2, []int{5, 8})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		data string
		want string
	}{
		{`[{"date":"2027-02-09","status":"Open"},{"date":"2027-02-07","status":"Open"},{"date":"2027-02-08","status":"Open"},{"date":"2027-02-06T00:00:00Z","status":"Open","restrictions":[{"Time":3,"RestrictionType":0,"TimeUnit":0}]}]`, "min"},
		{`[{"date":"2027-02-06","status":"Close","price":250}]`, "closed"},
		{`[{"date":"2027-02-06","status":"Open","restrictions":[{"RestrictionType":5,"Time":0}]}]`, "arrival"},
		{`[{"date":"2027-02-07","status":"Open","restrictions":[{"RestrictionType":6,"Time":0}]}]`, "departure"},
		{`[{"date":"2027-02-06","status":"Open"},{"date":"2027-02-07","status":"Close"}]`, "unknown"},
		{`[{"date":"2027-02-06","status":"Open","restrictions":[{"Time":3}]}]`, "unknown"},
		{`[]`, "unknown"}, {`broken`, "unknown"},
	} {
		calls := 0
		http.DefaultTransport = calendarTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			body := `<div data-label-tooltip-unavailable="Sem disponibilidade"></div>`
			if calls == 2 {
				if r.URL.Path != "/availability_v4/q/17134/16/2027-02-06/2027-02-17/2/2/5,8" || r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
					t.Fatal(r.URL)
				}
				body = tc.data
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		result, e := FetchCommercial(context.Background(), s)
		var i *StayIssue
		if calls != 2 || !errors.Is(e, ErrNoPrices) || len(result.Categories) != 0 {
			t.Fatal(calls, e)
		}
		if !errors.As(e, &i) {
			if tc.want != "unknown" {
				t.Fatal(tc, e)
			}
			continue
		}
		switch tc.want {
		case "min":
			if i.Minimum != 3 || i.SuggestedOut.Day() != 9 {
				t.Fatal(i)
			}
		case "closed":
			if !i.Unavailable {
				t.Fatal(i)
			}
		case "arrival":
			if !i.ClosedArrival {
				t.Fatal(i)
			}
		case "departure":
			if !i.ClosedDeparture || i.Unavailable {
				t.Fatal(i)
			}
		default:
			t.Fatal(tc, i)
		}
	}
}

func TestRestrictionTooltipFallback(t *testing.T) {
	_, err := ExtractPrices(`<span class="col-12 restriction-tooltip">Esta acomodação requer estadia mínima de 3 noites.</span>`)
	var issue *StayIssue
	if !errors.As(err, &issue) || issue.Minimum != 3 {
		t.Fatal(err)
	}
	_, err = ExtractPrices(`<div class="no-results-message-bold">Não existem quartos disponíveis para a ocupação indicada.</div>`)
	if !errors.As(err, &issue) || !issue.Unavailable {
		t.Fatal(err)
	}
}

func TestValidQuoteSkipsCalendar(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	calls := 0
	http.DefaultTransport = calendarTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `<div data-room-name="Quarto Duplo"><span class="price-total-bold">R$ 420,00</span></div><span class="restriction-tooltip">Esta acomodação requer estadia mínima de 3 noites.</span>`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	s, _ := ParseLink(sampleURL, 0)
	r, err := FetchCommercial(context.Background(), s)
	if calls != 1 || err != nil || len(r.Categories) != 1 || r.Categories[0].TotalCents != 42000 {
		t.Fatal(calls, r, err)
	}
}

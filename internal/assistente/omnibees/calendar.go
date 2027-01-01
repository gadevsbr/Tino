package omnibees

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// StayIssue describes a failed search, never a bookable rate.
type StayIssue struct {
	Minimum                                     int
	ClosedArrival, ClosedDeparture, Unavailable bool
	SuggestedIn, SuggestedOut                   time.Time
}

func (i *StayIssue) Error() string { return "restrição de hospedagem na OmniBees" }
func (i *StayIssue) Unwrap() error { return ErrNoPrices }

// Numeric codes used by the OmniBees v4 booking calendar.
const (
	minStay     = 0
	maxStay     = 1
	stayThrough = 4
	noArrival   = 5
	noDeparture = 6
)

type calendarDay struct {
	Date, Status string
	Restrictions []struct {
		RestrictionType *int
		Time, TimeUnit  int
	}
}

func (d calendarDay) open() bool { return d.Status == "Open" || d.Status == "OnRequest" }
func (d calendarDay) rule(kind int) int {
	for _, r := range d.Restrictions {
		if r.RestrictionType != nil && *r.RestrictionType == kind && r.TimeUnit == 0 {
			return max(1, r.Time)
		}
	}
	return 0
}

func calendarIssue(days []calendarDay, s Search) *StayIssue {
	byDate := map[string]calendarDay{}
	for _, d := range days {
		if len(d.Date) >= 10 {
			byDate[d.Date[:10]] = d
		}
	}
	day := func(t time.Time) calendarDay { return byDate[t.Format(time.DateOnly)] }
	first := day(s.CheckIn)
	nights := int(s.CheckOut.Sub(s.CheckIn) / (24 * time.Hour))
	issue := &StayIssue{ClosedArrival: first.rule(noArrival) > 0, ClosedDeparture: day(s.CheckOut).rule(noDeparture) > 0}
	if first.rule(minStay) > nights {
		issue.Minimum = first.rule(minStay)
	}
	for date := s.CheckIn; date.Before(s.CheckOut); date = date.AddDate(0, 0, 1) {
		switch day(date).Status {
		case "Close", "Closed", "SoldOut", "Unavailable", "NotAvailable":
			issue.Unavailable = true
		}
	}
	if !issue.ClosedArrival && !issue.ClosedDeparture && !issue.Unavailable && issue.Minimum == 0 {
		return nil
	}
	// Do not suggest dates based on missing days or a closed intervening night.
	for offset := 0; offset <= 7; offset++ {
		in := s.CheckIn.AddDate(0, 0, offset)
		arrival := day(in)
		if !arrival.open() || arrival.rule(noArrival) > 0 {
			continue
		}
		length := max(nights, arrival.rule(minStay))
		if length > 90 || (arrival.rule(maxStay) > 0 && length > arrival.rule(maxStay)) {
			continue
		}
		out := in.AddDate(0, 0, length)
		if !day(out).open() || day(out).rule(noDeparture) > 0 {
			continue
		}
		ok := true
		for t := in; t.Before(out); t = t.AddDate(0, 0, 1) {
			if !day(t).open() || day(t).rule(stayThrough) > length {
				ok = false
				break
			}
		}
		if ok && (in != s.CheckIn || out != s.CheckOut) {
			issue.SuggestedIn, issue.SuggestedOut = in, out
			break
		}
	}
	return issue
}

func checkCalendar(ctx context.Context, s Search) *StayIssue {
	if s.URL == nil || !s.CheckOut.After(s.CheckIn) || s.CheckOut.Sub(s.CheckIn) > 365*24*time.Hour {
		return nil
	}
	ages := make([]string, len(s.Ages))
	for i, n := range s.Ages {
		ages[i] = strconv.Itoa(n)
	}
	if len(ages) == 0 {
		ages = []string{"0"}
	}
	path := fmt.Sprintf("https://book.omnibees.com/availability_v4/q/17134/16/%s/%s/%d/%d/%s", s.CheckIn.Format(time.DateOnly), s.CheckOut.AddDate(0, 0, 10).Format(time.DateOnly), s.Adults, s.Children, strings.Join(ages, ","))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	client := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	var days []calendarDay
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || json.Unmarshal(data, &days) != nil {
		return nil
	}
	return calendarIssue(days, s)
}

var minNights = regexp.MustCompile(`(?i)estadia mínima de ([0-9]+) noites?\b`)

// Restriction tooltips are distinct from calendar translation strings, which
// include "Sem disponibilidade" even on pages containing valid rates.
func restrictionFromPage(root *html.Node) *StayIssue {
	i := &StayIssue{}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && hasClass(n, "no-results-message-bold") && !hidden(n) && strings.Contains(textContent(n), "Não existem quartos disponíveis") {
			i.Unavailable = true
		}
		if n.Type == html.ElementNode && hasClass(n, "restriction-tooltip") {
			t := strings.Join(strings.Fields(textContent(n)), " ")
			if m := minNights.FindStringSubmatch(t); m != nil {
				v, err := strconv.Atoi(m[1])
				if err == nil && (i.Minimum == 0 || v < i.Minimum) {
					i.Minimum = v
				}
			}
			if strings.Contains(t, "Check-in indisponível") {
				i.ClosedArrival = true
			}
			if strings.Contains(t, "Check-out indisponível") {
				i.ClosedDeparture = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(root)
	if i.Unavailable || i.ClosedArrival || i.ClosedDeparture || i.Minimum > 0 {
		return i
	}
	return nil
}

// FetchCommercial checks the same calendar that powers the booking widget
// only when the result contains no usable quote for this occupancy.
func FetchCommercial(ctx context.Context, s Search) (Result, error) {
	result, err := FetchResult(ctx, s)
	if ctx.Err() != nil || (err == nil && len(result.Categories) > 0) {
		return result, err
	}
	if issue := checkCalendar(ctx, s); issue != nil {
		return Result{}, issue
	}
	var fallback *StayIssue
	if errors.As(err, &fallback) && !fallback.Unavailable && !fallback.ClosedArrival && !fallback.ClosedDeparture && fallback.Minimum <= int(s.CheckOut.Sub(s.CheckIn).Hours()/24) {
		return Result{}, ErrNoPrices
	}
	return result, err
}

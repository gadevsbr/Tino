package app

import (
	"fmt"
	"time"
)

const suggestStay = "PUBLIC_QUOTE_SUGGEST_STAY"

// The hotel closed arrivals on this date only. Guests may still depart then.
func closedArrival(in time.Time) bool {
	return in.Year() == 2027 && in.Month() == time.January && in.Day() == 1
}

func alternativeStay(in, out time.Time) (string, string) {
	start := in
	reason := ""
	if closedArrival(in) {
		start = in.AddDate(0, 0, 1)
		reason = "Não temos entrada em *01/01/2027*.\n"
	}
	label, min, short := packageRule(start, out)
	if !short && reason == "" {
		return "", ""
	}
	end := out
	if short {
		end = start.AddDate(0, 0, min)
	}
	dates := start.Format("02/01/2006") + " a " + end.Format("02/01/2006")
	return dates, fmt.Sprintf("%sO período exige um *pacote mínimo de %d diárias* (%s).\n\nPodemos usar *chegada em %s* e *saída em %s* para consultar os valores? Responda *sim*, envie outras datas ou digite *atendente*.", reason, min, label, start.Format("02/01/2006"), end.Format("02/01/2006"))
}

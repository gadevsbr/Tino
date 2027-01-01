package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gadevsbr/tino/internal/assistente/omnibees"
)

func stayProblem(err error, p publicQuotePayload) (string, string) {
	var i *omnibees.StayIssue
	if !errors.As(err, &i) {
		return "Não consegui confirmar os valores nem a disponibilidade agora.", ""
	}
	var reasons []string
	if i.ClosedArrival {
		reasons = append(reasons, "A *chegada* em "+p.CheckIn+" está fechada.")
	}
	if i.ClosedDeparture {
		reasons = append(reasons, "A *saída* em "+p.CheckOut+" está fechada.")
	}
	if i.Unavailable {
		reasons = append(reasons, "Não há disponibilidade para essa quantidade de hóspedes no período solicitado.")
	}
	if i.Minimum > 0 && !i.ClosedArrival {
		reasons = append(reasons, fmt.Sprintf("Para chegada em %s, o mínimo é de *%d noites*.", p.CheckIn, i.Minimum))
	}
	var dates string
	if !i.SuggestedIn.IsZero() && i.SuggestedOut.After(i.SuggestedIn) {
		dates = i.SuggestedIn.Format("02/01/2006") + " a " + i.SuggestedOut.Format("02/01/2006")
	}
	return strings.Join(reasons, " "), dates
}

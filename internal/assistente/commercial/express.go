package commercial

import (
	"fmt"

	"regexp"
	"strings"

	"github.com/gadevsbr/tino/internal/assistente/utils"
)

var numericDate = regexp.MustCompile(`\b\d{1,2}/\d{1,2}(?:/\d{4})?\b`)
var monthRange = regexp.MustCompile(`\b(\d{1,2}) (?:a|ate|e(?: (?:vou embora|saio|retorno|volto))?) (?:no )?(?:dia )?(\d{1,2}) de (janeiro|fevereiro|marco|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro)(?: (?:de )?(\d{4}))?\b`)
var availability = regexp.MustCompile(`\b(?:tem|ta tendo|esta tendo|teria|ha|voces tem|quero|queria|preciso de|gostaria de) (?:saber )?(?:(?:o|um|uma|a) )?(?:quartos? (?:disponiveis|disponivel|livres?)|disponibilidade|vagas? (?:no hotel|para hospedagem)|orcamento|cotacao|valor da diaria|valor de hospedagem)\b|\b(?:quanto custa|qual o valor d[ao]) (?:a |um )?(?:diaria|quarto|hospedagem)\b`)

var trailingDateLabel = regexp.MustCompile(`(?i)\b(\d{1,2}/\d{1,2}(?:/\d{2,4})?)(entrada|chegada|sa[ií]da)\b`)

func SeparateDateLabels(message string) string {
	return trailingDateLabel.ReplaceAllString(message, "${2} ${1}")
}
func StayInput(message string) ([]string, string) {
	message = SeparateDateLabels(message)
	dates := numericDate.FindAllString(message, -1)
	if len(dates) > 0 {
		return dates, numericDate.ReplaceAllString(message, " ")
	}
	t := utils.Normalize(message)
	if m := monthRange.FindStringSubmatch(t); m != nil {
		for i, name := range strings.Fields("janeiro fevereiro marco abril maio junho julho agosto setembro outubro novembro dezembro") {
			if name == m[3] {
				suffix := fmt.Sprintf("/%02d", i+1)
				if m[4] != "" {
					suffix += "/" + m[4]
				}
				return []string{m[1] + suffix, m[2] + suffix}, monthRange.ReplaceAllString(t, " ")
			}
		}
	}
	return nil, message
}
func directQuote(message string) bool {
	t := utils.Normalize(message)
	if strings.Contains(t, "atendente") || strings.Contains(t, "humano") || strings.Contains(t, "cancelar") {
		return false
	}
	dates, _ := StayInput(message)
	return hasDatePair(message) || len(dates) >= 1 || availability.MatchString(t) || quoteWords.MatchString(t) || hasGuestDetails(message)
}

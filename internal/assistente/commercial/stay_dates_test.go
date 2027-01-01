package commercial

import (
	"testing"
	"time"
)

func TestRelativeStayDatesHotelTime(t *testing.T) {
	// 23:30 on New Year's Eve in Brazil.
	now := time.Date(2028, 1, 1, 2, 30, 0, 0, time.UTC)
	for input, want := range map[string]string{
		"Tem quartos disponíveis para hoje saída amanhã ?": "Tem quartos disponíveis para 31/12/2027 saída 01/01/2028 ?",
		"Entrada hoje":               "Entrada 31/12/2027",
		"Saída amanha":               "Saída 01/01/2028",
		"de hoje a depois de amanhã": "de 31/12/2027 a 02/01/2028",
		"amanhã":                     "01/01/2028",
		"saída amanhã entrada hoje":  "saída 01/01/2028 entrada 31/12/2027",
		"hoje ou amanhã":             "hoje ou amanhã",
		"O restaurante abre hoje?":   "O restaurante abre hoje?",
		"Não quero reservar hoje":    "Não quero reservar hoje",
	} {
		if got := RelativeStayDates(input, now); got != want {
			t.Errorf("%s -> %s, want %s", input, got, want)
		}
	}
}

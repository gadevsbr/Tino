package commercial

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/utils"
)

const monthNames = "janeiro fevereiro marco abril maio junho julho agosto setembro outubro novembro dezembro"

var labelledDate = regexp.MustCompile(`(?i)\b(chegada|entrada|check[ -]?in|sa[ií]da|check[ -]?out)\s*[:=–-]?\s*(?:(?:no )?dia\s+)?(\d{1,2}(?:/\d{1,2}(?:/\d{4})?)?)\b`)
var shortYear = regexp.MustCompile(`\b(\d{1,2}/\d{1,2})/(\d{2})\b`)
var namedMonth = regexp.MustCompile(`\b(` + strings.ReplaceAll(monthNames, " ", "|") + `)(?: (?:de )?(\d{4}))?\b`)

func ExpandYears(raw string) string {
	return shortYear.ReplaceAllString(raw, "${1}/20${2}")
}
func MonthSuffix(raw string) string {
	matches := namedMonth.FindAllStringSubmatch(utils.Normalize(raw), -1)
	if len(matches) != 1 {
		return ""
	}
	for i, name := range strings.Fields(monthNames) {
		if name == matches[0][1] {
			suffix := fmt.Sprintf("/%02d", i+1)
			if year := matches[0][2]; year != "" {
				suffix += "/" + year
			}
			return suffix
		}
	}
	return ""
}

// Labelled dates take precedence over position, including when the guest
// gives departure first. A bare day is never treated as a month or an age.
func LabelledDates(raw string) (in, out, rest string) {
	raw = ExpandYears(raw)
	matches := labelledDate.FindAllStringSubmatch(raw, -1)
	if len(matches) != 2 {
		return "", "", raw
	}
	for _, m := range matches {
		switch utils.Normalize(m[1]) {
		case "chegada", "entrada", "check in", "checkin":
			in = m[2]
		default:
			out = m[2]
		}
	}
	rest = labelledDate.ReplaceAllString(raw, " ")
	if in == "" || out == "" || numericDate.MatchString(rest) {
		return "", "", raw
	}
	return in, out, rest
}

func hasDatePair(raw string) bool {
	in, _, _ := LabelledDates(raw)
	return in != ""
}

var relativeDay = regexp.MustCompile(`(?i)\b(?:depois\s+de\s+amanh[ãa]|amanh[ãa]|hoje)`)
var stayContext = regexp.MustCompile(`\b(?:entrad[ao]|chegada|saida|saio|chego|check ?in|check ?out|quartos?|hospedagem|diarias?|pernoite|casal|adultos?|reservar|vagas?|disponibilidade|orcamento)\b`)
var shortRelative = regexp.MustCompile(`^(?:(?:de|para|pra|ate|a|e|pro|dia|hoje|amanha|depois) ?)+$`)

// Resolve calendar days in hotel time, independently of the Windows timezone.
func RelativeStayDates(raw string, now time.Time) string {
	if !relativeDay.MatchString(raw) {
		return raw
	}
	normalized := utils.Normalize(raw)
	if !stayContext.MatchString(normalized) && !shortRelative.MatchString(normalized) && !numericDate.MatchString(raw) {
		return raw
	}
	if strings.Contains(" "+normalized+" ", " nao ") || strings.Contains(" "+normalized+" ", " ou ") {
		return raw
	}
	today := hotelTime(now)
	return relativeDay.ReplaceAllStringFunc(raw, func(word string) string {
		n := 0
		switch utils.Normalize(word) {
		case "amanha":
			n = 1
		case "depois de amanha":
			n = 2
		}
		return today.AddDate(0, 0, n).Format("02/01/2006")
	})
}

package commercial

import (
	"fmt"
	"regexp"
	"strings"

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

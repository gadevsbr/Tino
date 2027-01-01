package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/utils"
)

type pendingDays struct{ In, Out int }

var monthAnswer = regexp.MustCompile(`^(?:mes |mes de )?(\d{1,2})(?: (\d{4}))?$`)

func (d pendingDays) prompt() string {
	return fmt.Sprintf("Entendi *chegada dia %02d* e *saída dia %02d*. De qual *mês e ano*?", d.In, d.Out)
}
func (d pendingDays) suffix(raw string) string {
	if m := monthAnswer.FindStringSubmatch(utils.Normalize(raw)); m != nil {
		suffix := "/" + m[1]
		if m[2] != "" {
			suffix += "/" + m[2]
		}
		return suffix
	}
	if m := reviewDate.FindStringSubmatch(raw); m != nil {
		day, _ := strconv.Atoi(m[1])
		if day != d.In && day != d.Out {
			return ""
		}
		return strings.TrimPrefix(m[0], m[1])
	}
	return commercial.MonthSuffix(raw)
}

// Resolve both dates before invoking either single-field interpretation or
// review editing. While waiting for a month, never confirm the stale summary.
func (p *publicQuotePayload) resolveDays(raw string, review bool) (string, string) {
	raw = commercial.ExpandYears(raw)
	in, out, rest := commercial.LabelledDates(raw)
	if in == "" && p.Days == nil {
		return raw, ""
	}
	if in == "" {
		if len(reviewDate.FindAllString(raw, -1)) >= 2 || utils.Normalize(raw) == "voltar" && review {
			p.Days = nil
			return raw, ""
		}
		suffix := p.Days.suffix(raw)
		if !review {
			_, more := commercial.StayInput(raw)
			p.keepGuests(more)
		}
		if suffix == "" {
			return raw, p.Days.prompt()
		}
		in = fmt.Sprintf("%02d", p.Days.In) + suffix
		out = fmt.Sprintf("%02d", p.Days.Out) + suffix
		rest = ""
	} else if !strings.Contains(in, "/") || !strings.Contains(out, "/") {
		a, _ := strconv.Atoi(strings.Split(in, "/")[0])
		b, _ := strconv.Atoi(strings.Split(out, "/")[0])
		if !review {
			p.keepGuests(rest)
			rest = ""
		}
		if a < 1 || b > 31 || b <= a {
			p.Days = nil
			if review {
				p.Edit = "datas"
			}
			return raw, "Envie a *chegada* e a *saída* completas, com dia, mês e ano de cada uma."
		}
		p.Days = &pendingDays{a, b}
		suffix := commercial.MonthSuffix(raw)
		for _, v := range []string{in, out} {
			if i := strings.IndexByte(v, '/'); i >= 0 {
				suffix = v[i:]
			}
		}
		if suffix == "" {
			return raw, p.Days.prompt()
		}
		in = fmt.Sprintf("%02d", a) + suffix
		out = fmt.Sprintf("%02d", b) + suffix
	}
	start, ok := stayDate(in, commercial.HotelToday(), true)
	end, valid := stayDate(out, start.Format("02/01/2006"), false)
	if !ok || !valid || !end.After(start) || !publicCheckInAllowed(start, time.Now()) {
		if review {
			p.Edit = "datas"
		}
		return raw, "Confira as datas. Envie *chegada* e *saída* válidas em DD/MM/AAAA, com a saída depois da chegada."
	}
	p.Days = nil
	return start.Format("02/01/2006") + " a " + end.Format("02/01/2006") + " " + rest, ""
}

func (p *publicQuotePayload) keepGuests(raw string) {
	w := words(raw)
	if guestHint.MatchString(w) && !strings.HasSuffix(" "+p.PendingGuests, " "+w) {
		p.PendingGuests = strings.TrimSpace(p.PendingGuests + " " + w)
	}
}

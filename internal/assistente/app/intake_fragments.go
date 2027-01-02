package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/utils"
)

var numericOptions = regexp.MustCompile(`(?i)\b(\d{1,2}/\d{1,2}(?:/\d{4})?)\s+(?:a|até|ate)\s+(\d{1,2}/\d{1,2}(?:/\d{4})?)\s+ou\s+(\d{1,2}/\d{1,2}(?:/\d{4})?)\s+(?:a|até|ate)\s+(\d{1,2}/\d{1,2}(?:/\d{4})?)\b`)
var alternativeDays = regexp.MustCompile(`\b(\d{1,2}) (?:a|ate) (\d{1,2}) ou (\d{1,2}) (?:a|ate) (\d{1,2}) de [a-z]+(?: (?:de )?\d{4})?\b`)
var singleDay = regexp.MustCompile(`^(entrada|chegada|saida) (?:dia )?(\d{1,2})(?: de [a-z]+(?: (?:de )?\d{4})?)?(?: (.+))?$`)

// Keep both alternatives out of the quote until the guest chooses.
func (p *publicQuotePayload) dateFragment(raw string, review bool) (string, string) {
	raw = commercial.ExpandYears(raw)
	t := utils.Normalize(raw)
	if m := numericOptions.FindStringSubmatch(raw); m != nil {
		p.Periods = []string{m[1] + " a " + m[2], m[3] + " a " + m[4]}
		p.Days = nil
		p.ArrivalDay = ""
		if !review {
			p.keepGuests(numericOptions.ReplaceAllString(raw, " "))
		}
	} else if m := alternativeDays.FindStringSubmatch(t); m != nil && commercial.MonthSuffix(m[0]) != "" {
		suffix := commercial.MonthSuffix(m[0])
		p.Periods = []string{m[1] + suffix + " a " + m[2] + suffix, m[3] + suffix + " a " + m[4] + suffix}
		p.Days = nil
		p.ArrivalDay = ""
		if !review {
			p.keepGuests(alternativeDays.ReplaceAllString(t, " "))
		}
	}
	if len(p.Periods) == 2 {
		switch t {
		case "1", "primeiro", "o primeiro", "primeira", "a primeira":
			raw = p.Periods[0]
		case "2", "segundo", "o segundo", "segunda", "a segunda":
			raw = p.Periods[1]
		default:
			if ds, _ := commercial.StayInput(raw); len(ds) != 2 || strings.Contains(" "+t+" ", " ou ") {
				return raw, fmt.Sprintf("Qual período quer consultar primeiro?\n*1* – %s\n*2* – %s\nResponda *1* ou *2*, ou envie outras duas datas.", p.Periods[0], p.Periods[1])
			}
		}
		p.Periods = nil
	}
	if !review {
		if m := singleDay.FindStringSubmatch(t); m != nil && !strings.Contains(raw, "/") && (m[3] == "" || guestHint.MatchString(m[3])) && !strings.Contains(m[3], "saida") && !strings.Contains(m[3], "entrada") {
			suffix := commercial.MonthSuffix(t)
			if m[1] == "saida" && p.CheckIn == "" && p.ArrivalDay == "" {
				p.keepGuests(m[3])
				return raw, "Recebi a saída. Pode confirmar a *entrada* e a *saída* juntas, com dia, mês e ano?"
			}
			if m[1] != "saida" {
				p.Days = nil
				p.ArrivalDay = ""
				if suffix == "" {
					p.keepGuests(m[3])
					p.ArrivalDay = m[2]
					return raw, "Chegada dia *" + m[2] + "*. Qual o mês e o ano? Pode informar a saída junto."
				}
			} else if p.ArrivalDay != "" {
				raw = "entrada " + p.ArrivalDay + " saida " + m[2] + suffix + " " + m[3]
				p.ArrivalDay = ""
				return raw, ""
			}
			if suffix != "" {
				raw = m[2] + suffix + " " + m[3]
			}
		} else if p.ArrivalDay != "" && commercial.MonthSuffix(t) != "" && !strings.Contains(raw, "/") && !guestHint.MatchString(t) && !strings.Contains(t, "dia ") {
			raw = p.ArrivalDay + commercial.MonthSuffix(t)
		}
		if ds, _ := commercial.StayInput(raw); len(ds) > 0 {
			p.ArrivalDay = ""
		}
	}
	return raw, ""
}

var coupleCorrection = regexp.MustCompile(`^(?:vai ser |sera |quero |coloca )?(?:1 )?casal (?:em |por )cada (?:quarto|acomodacao)$`)
var familyBaby = regexp.MustCompile(`^(?:1 )?casal com (?:1 )?bebe de (\d{1,2}) (meses|anos?) (?:numa?|em 1) quarto e outro casal sem (?:filhos|criancas) (?:na outra|no outro)$`)
var withParents = regexp.MustCompile(`^(?:1 )?quarto (?:pra|para) mim e (?:minha|meu) filh[ao] de (\d{1,2})(?: anos?)? e outr[ao] (?:pros|para (?:os )?) ?meus pais$`)

func trimPeriodConnector(w string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(w, " a"), " de"))
}

func familyRooms(w string) []commercial.StayRoom {
	w = trimPeriodConnector(w)
	if m := familyBaby.FindStringSubmatch(w); m != nil {
		age, _ := strconv.Atoi(m[1])
		if m[2] == "meses" {
			age /= 12
		}
		if age < 18 {
			return []commercial.StayRoom{{Adults: 2, Children: countPtr(1), Ages: []int{age}}, {Adults: 2, Children: countPtr(0)}}
		}
	}
	if m := withParents.FindStringSubmatch(w); m != nil {
		age, _ := strconv.Atoi(m[1])
		if age < 18 {
			return []commercial.StayRoom{{Adults: 1, Children: countPtr(1), Ages: []int{age}}, {Adults: 2, Children: countPtr(0)}}
		}
	}
	return nil
}

var ordinalAge = regexp.MustCompile(`^(?:um|uma|outro|outra) de (\d{1,2})(?: anos?)?$`)
var namedAge = regexp.MustCompile(`^(?:crianca de |vai ter )?\d{1,2} (?:meses|mes|anos?)(?: na chegada)?$`)
var childCountAges = regexp.MustCompile(`^(\d+) de (\d+(?: e \d+)+) anos?$`)

func (p *publicQuotePayload) guestFragment(raw string) string {
	w := words(raw)
	prior := p.PendingGuests
	if prior == "" || strings.Contains(raw, "/") || negativeNumber.MatchString(raw) {
		return ""
	}
	if strings.HasPrefix(w, "quarto 2 ") {
		r1, ok := describedRoom(prior)
		r2, valid := describedRoom(strings.TrimPrefix(w, "quarto 2 "))
		if ok && valid && quantity(roomsRE, prior) <= 1 {
			p.DraftRooms = []commercial.StayRoom{r1, r2}
			p.PendingGuests = ""
			return "Anotei os *dois quartos* separadamente. Quais são as datas de entrada e saída?"
		}
	}
	if ad := quantity(adultsRE, prior); ad > 5 && quantity(kidsRE, prior) > 0 {
		if other := quantity(adultsRE, w); other > 0 && other != ad && other != p.AlternativeAdults {
			p.AlternativeAdults = other
			return fmt.Sprintf("Você mencionou %d e depois %d adultos. Quantos adultos vão ao todo?", ad, other)
		}
		if p.AlternativeAdults > 0 {
			if namedAge.MatchString(w) && !ageRE.MatchString(prior) {
				p.PendingGuests += " " + ageRE.FindString(w)
				return fmt.Sprintf("Anotei a idade. São %d ou %d adultos?", ad, p.AlternativeAdults)
			}
			if w == strconv.Itoa(ad) || w == strconv.Itoa(p.AlternativeAdults) || w == fmt.Sprintf("%d adultos", ad) || w == fmt.Sprintf("%d adultos", p.AlternativeAdults) {
				p.PendingGuests = adultsRE.ReplaceAllString(prior, strings.Fields(w)[0]+" adultos")
				p.AlternativeAdults = 0
				return "Total atualizado. Quais as datas de entrada e saída?"
			}
			return "Confirme o total de adultos para eu continuar."
		}
		if quantity(roomsRE, w) == 1 {
			return "O grupo passa do limite de 5 pessoas por quarto. Para verificar uma divisão, quais são as datas de entrada e saída?"
		}
	}
	if n := quantity(kidsRE, prior); n > 0 && !ageRE.MatchString(prior) {
		if m := ordinalAge.FindStringSubmatch(utils.Normalize(raw)); m != nil && n > 1 {
			age, _ := strconv.Atoi(m[1])
			if age >= 18 {
				return "Confira a idade da criança."
			}
			p.FragmentAges = append(p.FragmentAges, age)
			if len(p.FragmentAges) < n {
				return fmt.Sprintf("Anotei %d anos. Qual a idade da próxima criança?", age)
			}
			for _, v := range p.FragmentAges {
				p.PendingGuests += fmt.Sprintf(" %d anos", v)
			}
			p.FragmentAges = nil
			return "Anotei as idades das crianças. Quando vocês chegam e quando saem?"
		}
		if namedAge.MatchString(w) && n == 1 {
			p.PendingGuests += " " + ageRE.FindString(w)
			return "Anotei a idade da criança. Quais são as datas de entrada e saída?"
		}
		if ages := explicitPair(raw); len(ages) == 2 && n == 2 && !adultsRE.MatchString(w) && !roomsRE.MatchString(w) && !peopleRE.MatchString(w) {
			p.PendingGuests += fmt.Sprintf(" %d anos %d anos", ages[0], ages[1])
			return "Anotei as duas idades. Quando vocês chegam e quando saem?"
		}
	}
	if quantity(kidsRE, prior) < 0 && (adultsRE.MatchString(prior) || coupleRE.MatchString(prior)) {
		if m := childCountAges.FindStringSubmatch(w); m != nil {
			n, _ := strconv.Atoi(m[1])
			if n > 0 && n <= 5 && len(naturalAges(m[2], n)) == n {
				p.PendingGuests += " " + m[1] + " criancas de " + m[2] + " anos"
				return "Anotei a quantidade e as idades das crianças. Quais são as datas de entrada e saída?"
			}
		}
		if kidsRE.FindString(w) == w && quantity(kidsRE, w) > 0 {
			p.PendingGuests += " " + w
			return "Qual a idade de cada criança? Pode enviar as datas também."
		}
	}
	return ""
}

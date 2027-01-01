package app

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/utils"
)

const childQuestion = "Vai ter *crianças*? Responda *não* ou envie a quantidade e as idades. Ex.: 2 crianças de 4 e 7 anos."
const childDetailsPrompt = "Quantas *crianças* e quais as *idades*? Ex.: 2 crianças de 4 e 7 anos."
const adultQuestion = "Quantos *adultos* ficarão neste quarto? Pode incluir as crianças e as idades na mesma mensagem."

var (
	adultsRE  = regexp.MustCompile(`\b(\d+) adultos?\b`)
	roomsRE   = regexp.MustCompile(`\b(\d+) quartos?\b`)
	peopleRE  = regexp.MustCompile(`\b(\d+) (?:pessoas?|hospedes?)\b`)
	coupleRE  = regexp.MustCompile(`\b(?:1 )?casal\b`)
	onlyRE    = regexp.MustCompile(`\b(?:so|apenas|somente) (?:nos 2|(?:1 )?casal|(?:\d+ )?adultos?)\b|\b(?:sem|nenhuma|nao tem|nao temos) (?:criancas?|filhos?)\b`)
	kidsRE    = regexp.MustCompile(`\b(\d+) (?:criancas?|filh[oa]s?|menin[oa]s?|bebes?)\b`)
	countRE   = regexp.MustCompile(`^(?:sim |tenho |tem )?(\d+)(?: (?:de|com) (.+))?$`)
	ageRE     = regexp.MustCompile(`\b(\d+) (meses|mes|anos?)\b`)
	ageListRE = regexp.MustCompile(`^(?:(?:de|com|tem|e|outra|outro|uma|um|anos?|idades?|sao) |\d+ )+$`)
	twinsRE   = regexp.MustCompile(`\bgeme[oa]s\b`)
)

func words(raw string) string {
	parts := strings.Fields(utils.Normalize(raw))
	for i, w := range parts {
		switch w {
		case "suite":
			parts[i] = "quarto"
		case "suites":
			parts[i] = "quartos"
		case "uma", "um":
			parts[i] = "1"
		case "dois", "duas":
			parts[i] = "2"
		case "tres":
			parts[i] = "3"
		case "quatro":
			parts[i] = "4"
		case "cinco":
			parts[i] = "5"
		}
	}
	s := bedType.ReplaceAllString(strings.Join(parts, " "), " ")
	s = strings.Join(strings.Fields(s), " ")
	s = roomBed.ReplaceAllString(s, "$1")
	if solo.MatchString(s) {
		return "so 1 adulto"
	}
	if m := couples.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return strings.Replace(s, m[1]+" casais", strconv.Itoa(2*n)+" adultos", 1)
	}
	return s
}
func quantity(re *regexp.Regexp, s string) int {
	if m := re.FindStringSubmatch(s); m != nil {
		v, _ := strconv.Atoi(m[1])
		return v
	}
	return -1
}
func stayDate(raw, ref string, arrival bool) (time.Time, bool) {
	d, ok := correctedDate(raw, ref)
	base, _ := parseQuoteDate(ref)
	if ok && strings.Count(raw, "/") == 1 && ((arrival && d.Before(base)) || (!arrival && d.Month() < base.Month())) {
		return correctedDate(raw, base.AddDate(1, 0, 0).Format("02/01/2006"))
	}
	return d, ok
}
func naturalAges(s string, expected int) []int {
	if negativeNumber.MatchString(s) {
		return nil
	}
	s = ageText(utils.Normalize(s), expected)
	if s == "" {
		return nil
	}
	for i, v := range []string{"zero", "um", "dois", "tres", "quatro", "cinco", "seis", "sete", "oito", "nove", "dez", "onze", "doze", "treze", "quatorze", "quinze", "dezesseis", "dezessete"} {
		s = strings.TrimSpace(strings.ReplaceAll(" "+s+" ", " "+v+" ", " "+strconv.Itoa(i)+" "))
	}
	if ageListRE.MatchString(s + " ") {
		if ages, ok := parseAges(strings.Join(reviewNumber.FindAllString(s, -1), " "), expected); ok {
			return ages
		}
	}
	matches := ageRE.FindAllStringSubmatch(s, -1)
	if len(matches) != expected || len(reviewNumber.FindAllString(s, -1)) != expected {
		return nil
	}
	var ages []int
	for _, m := range matches {
		age, err := strconv.Atoi(m[1])
		if err != nil {
			return nil
		}
		if strings.HasPrefix(m[2], "mes") {
			age /= 12
		}
		if age > 17 {
			return nil
		}
		ages = append(ages, age)
	}
	return ages
}

// A negative count means the guest has not supplied a child count yet.
func childInput(s string, standalone bool) (int, []int) {
	if standalone {
		switch s {
		case "nao", "nao obrigado", "nao obrigada", "nao teremos", "nao havera", "n", "nenhuma", "nenhum", "negativo", "nao tem", "nao temos", "sem", "nao vai", "nao vai ter":
			return 0, nil
		}
	}
	if pair := describedPair(s); len(pair) == 2 {
		return 2, pair
	}
	original := s
	s = roomsRE.ReplaceAllString(s, "")
	s = adultsRE.ReplaceAllString(s, "")
	n := quantity(kidsRE, s)
	twins := twinsRE.MatchString(s)
	if twins {
		n = 2
		s = twinsRE.ReplaceAllString(s, "")
	} else if n >= 0 {
		if len(kidsRE.FindAllString(s, -1)) > 1 {
			return -1, nil
		}
		s = s[kidsRE.FindStringIndex(s)[1]:]
	} else if onlyRE.MatchString(original) || strings.Contains(s, "so nos 2") {
		return 0, nil
	} else if standalone {
		if strings.Contains(s, "outra de") || strings.Contains(s, "outro de") {
			n = 2
			s = strings.TrimPrefix(strings.TrimPrefix(s, "sim "), "1 ")
		} else if m := countRE.FindStringSubmatch(s); m != nil {
			n, _ = strconv.Atoi(m[1])
			s = m[2]
		} else if len(ageRE.FindAllString(s, -1)) == 1 && len(reviewNumber.FindAllString(s, -1)) == 1 {
			n = 1
		}
	}
	if n <= 0 || n > 100 {
		return n, nil
	}
	s = strings.TrimSpace(coupleRE.ReplaceAllString(s, ""))
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(s, "sim "), "tenho "))
	if ages := naturalAges(s, n); len(ages) == n {
		return n, ages
	}
	if n == 2 && oneKnown.MatchString(s) && len(ageRE.FindAllString(s, -1)) == 1 {
		if m := ageRE.FindString(s); m != "" {
			return n, naturalAges(m, 1)
		}
	}
	if n == 2 && (twins || (kidsRE.MatchString(original) && strings.HasSuffix(s, " anos"))) && len(reviewNumber.FindAllString(s, -1)) == 1 {
		if ages := naturalAges(s, 1); len(ages) == 1 {
			return n, []int{ages[0], ages[0]}
		}
	}
	return n, nil
}

// Bed types are preferences, not evidence of occupancy.
var bedType = regexp.MustCompile(`\b(?:\d+ )?camas?(?: de)? (?:casal|solteiro)\b`)
var bedCount = regexp.MustCompile(`\b(?:quero |com )?\d+ camas?\b`)
var numberedChild = regexp.MustCompile(`\bcrianca (\d+) (?:de )?(\d+) (anos?|meses|mes)\b`)
var compoundAge = regexp.MustCompile(`\b(\d+) anos? e (?:[0-9]|10|11) (?:mes|meses)\b`)
var roomLabel = regexp.MustCompile(`\bquarto ([1-6]) (?:com )?(\d+) adultos?\b`)

func ageText(s string, n int) string {
	s = compoundAge.ReplaceAllString(s, "${1} anos")
	if m := numberedChild.FindAllStringSubmatch(s, -1); len(m) > 0 {
		if len(m) != n {
			return ""
		}
		for j, x := range m {
			if x[1] != strconv.Itoa(j+1) {
				return ""
			}
		}
		s = numberedChild.ReplaceAllString(s, "${2} ${3}")
	}
	return strings.TrimSpace(bedCount.ReplaceAllString(s, " "))
}

var solo = regexp.MustCompile(`^(?:a |ate )?(?:vou |estarei |viajo |irei )?(?:sozinh[oa]|so eu|apenas eu)$`)
var couples = regexp.MustCompile(`\b([1-5]) casais\b`)
var oneKnown = regexp.MustCompile(`\b(?:outr[ao]|segund[ao]) (?:eu )?(?:nao sei|nao lembro|nao tenho certeza|vou ver)\b`)

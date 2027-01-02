package app

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
)

var (
	partners     = regexp.MustCompile(`\beu (?:e )?(?:minha|meu) (?:esposa|marido|mulher|companheiro|companheira)\b`)
	familyChild  = regexp.MustCompile(`\b(?:meu|minha|nosso|nossa) filh[oa] (?:de |com )?(\d+) anos?\b`)
	eachCouple   = regexp.MustCompile(`\b(?:1 )?casal (?:em |por )cada\b`)
	perRoom      = regexp.MustCompile(`\b(?:cada|quarto \d+|primeiro quarto|segundo quarto|por quarto)\b`)
	childMention = regexp.MustCompile(`\b(?:criancas?|filh[oa]s?|meninas?|meninos?|bebes?|menores?|geme[oa]s|net[oa]s?)\b`)
	adultMention = regexp.MustCompile(`\b(?:adultos?|casal|casais|eu|somos|esposa|marido|pai|mae|avo|amig[oa]s?|irmaos?|irmas?)\b`)
	guestHint    = regexp.MustCompile(`\b(?:adultos?|casal|casais|hospedes?|pessoas?|eu|somos|esposa|marido|criancas?|filh[oa]s?|menina|menino|bebe|quartos?)\b`)
)

func countPtr(n int) *int { return &n }

// Derive counts only when the guest supplied both a total and its breakdown,
// or explicitly described the occupants. Unknown children stay unknown.
// The suite type alone does not establish occupancy. Require a family
// description for each suite before assigning either child.
var twoFamilies = regexp.MustCompile(`^(?:para )?2 quartos (?:1 )?casal (?:com |xm |e )?(?:1 )?(?:filh[oa]|crianca) (?:de )?(\d{1,2}) anos? (?:e )?(?:outr[ao]|1) casal (?:com |xm |e )?(?:1 )?(?:filh[oa]|crianca) (?:de )?(\d{1,2}) anos?$`)

func localRooms(w string) []commercial.StayRoom {
	if m := twoFamilies.FindStringSubmatch(trimPeriodConnector(w)); m != nil {
		first, _ := strconv.Atoi(m[1])
		second, _ := strconv.Atoi(m[2])
		if first < 18 && second < 18 {
			return []commercial.StayRoom{{Adults: 2, Children: countPtr(1), Ages: []int{first}}, {Adults: 2, Children: countPtr(1), Ages: []int{second}}}
		}
	}
	rooms := quantity(roomsRE, w)
	if rooms >= 2 && rooms <= 6 {
		labels := roomLabel.FindAllStringSubmatchIndex(w, -1)
		if len(labels) == rooms {
			var result []commercial.StayRoom
			for j, m := range labels {
				if w[m[2]:m[3]] != strconv.Itoa(j+1) {
					return nil
				}
				end := len(w)
				if j+1 < rooms {
					end = labels[j+1][0]
				}
				part := w[m[4]:end]
				adults := quantity(adultsRE, part)
				n, ages := childInput(part, false)
				if adults < 1 || adults > 5 || n < 0 || n > 5-adults || len(ages) != n {
					return nil
				}
				result = append(result, commercial.StayRoom{Adults: adults, Children: countPtr(n), Ages: ages})
			}
			return result
		}
	}
	if rooms == 2 && eachCouple.MatchString(w) && strings.Contains(w, "1 com crianca de ") {
		if m := ageRE.FindAllStringSubmatch(w, -1); len(m) == 1 && strings.HasPrefix(m[0][2], "ano") {
			age, err := strconv.Atoi(m[0][1])
			if err == nil && age < 18 {
				return []commercial.StayRoom{{Adults: 2, Children: countPtr(1), Ages: []int{age}}, {Adults: 2, Children: countPtr(0)}}
			}
		}
	}
	if rooms > 1 || rooms == 0 {
		return nil
	}
	if partners.MatchString(w) && len(familyChild.FindAllString(w, -1)) == 1 && len(ageRE.FindAllString(w, -1)) == 1 {
		m := familyChild.FindStringSubmatch(w)
		age, err := strconv.Atoi(m[1])
		if err == nil && age < 18 && strings.HasSuffix(strings.TrimSuffix(w, " a"), m[0]) && !adultsRE.MatchString(w) && !peopleRE.MatchString(w) {
			return []commercial.StayRoom{{Adults: 2, Children: countPtr(1), Ages: []int{age}}}
		}
	}
	if total := quantity(peopleRE, w); total > 0 && total <= 5 && len(kidsRE.FindAllString(w, -1)) == 1 {
		n, ages := childInput(w, false)
		if n >= 0 && n < total && (!adultsRE.MatchString(w) || quantity(adultsRE, w) == total-n) {
			return []commercial.StayRoom{{Adults: total - n, Children: countPtr(n), Ages: ages}}
		}
	}
	return nil
}

func groundedRooms(w string, rs []commercial.StayRoom) bool {
	if len(rs) == 0 || !guestHint.MatchString(w) {
		return false
	}
	rooms := quantity(roomsRE, w)
	if rooms >= 0 && rooms != len(rs) || len(rs) > 1 && !perRoom.MatchString(w) {
		return false
	}
	adults, children := 0, 0
	// Counts and room labels cannot serve as evidence of a child's age.
	evidence := w
	for _, re := range []*regexp.Regexp{roomsRE, adultsRE, kidsRE, peopleRE} {
		evidence = re.ReplaceAllString(evidence, " ")
	}
	numbers := strings.Fields(evidence)
	for _, r := range rs {
		adults += r.Adults
		if r.Children != nil {
			children += *r.Children
		}
		for _, age := range r.Ages {
			found := false
			for _, v := range numbers {
				if n, e := strconv.Atoi(v); e == nil && n == age {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	if children > 0 && !childMention.MatchString(w) {
		return false
	}
	if !adultMention.MatchString(w) && !(peopleRE.MatchString(w) && children > 0) {
		return false
	}
	if peopleRE.MatchString(w) && children == 0 && !adultsRE.MatchString(w) && !onlyRE.MatchString(w) {
		return false
	}
	if len(rs) == 1 && onlyRE.MatchString(w) && children > 0 {
		return false
	}
	if len(rs) == 1 && kidsRE.MatchString(w) && children > 0 {
		_, given := childInput(w, false)
		if len(given) > 0 && fmt.Sprint(given) != fmt.Sprint(rs[0].Ages) {
			return false
		}
	}
	if len(rs) == 1 && len(adultsRE.FindAllString(w, -1)) > 1 {
		return false
	}
	if len(rs) == 1 && adultsRE.MatchString(w) && quantity(adultsRE, w) != adults {
		return false
	}
	if len(rs) == 1 && coupleRE.MatchString(w) && adults != 2 {
		return false
	}
	if len(kidsRE.FindAllString(w, -1)) == 1 && quantity(kidsRE, w) != children {
		return false
	}
	if total := quantity(peopleRE, w); total > 0 && !perRoom.MatchString(w) && total != adults+children {
		return false
	}
	if children == 0 && !onlyRE.MatchString(w) && quantity(kidsRE, w) != 0 {
		for j := range rs {
			rs[j].Children = nil
		}
	}
	return true
}

// Combine the current turn with the occupancy collected before the dates.
// The model cannot select prices, confirm a stay, or edit a completed room.
func (a *App) intake(ctx context.Context, p *publicQuotePayload, text string) string {
	dates, rest := commercial.StayInput(text)
	w := words(strings.TrimSpace(p.PendingGuests + " " + rest))
	if negativeNumber.MatchString(rest) || len(dates) > 2 || len(w) > 3000 {
		return text
	}
	if ad := quantity(adultsRE, w); ad > 0 && len(adultsRE.FindAllString(w, -1)) == 1 && quantity(roomsRE, w) <= 1 && !coupleRE.MatchString(w) && !perRoom.MatchString(w) {
		if n, _ := childInput(w, false); ad+max(0, n) > 5 {
			return text
		}
	}
	if rs := familyRooms(w); len(rs) > 0 {
		p.DraftRooms = rs
		p.PendingGuests = ""
		return strings.Join(dates, " ")
	}
	complex := partners.MatchString(w) || perRoom.MatchString(w) || peopleRE.MatchString(w) && kidsRE.MatchString(w) || len(adultsRE.FindAllString(w, -1)) > 1
	bundled := len(dates) > 0 && guestHint.MatchString(w)
	if !complex && !bundled && (!guestHint.MatchString(w) || len(strings.Fields(w)) < 5) && !strings.Contains(w, "dia ") {
		return text
	}
	var proposal commercial.Stay
	if a.guestAssistant != nil {
		msg := strings.TrimSpace(p.PendingGuests + " " + text)
		ans, e := a.guestAssistant(ctx, commercial.StayRequest(msg))
		if e == nil && ans.Understood {
			proposal, _ = commercial.ParseStay(ans.Value)
		}
	}
	rs := localRooms(w)
	if len(rs) == 0 && groundedRooms(w, proposal.Rooms) {
		rs = proposal.Rooms
	}
	if len(rs) > 0 {
		p.DraftRooms = rs
		p.PendingGuests = ""
		rest = ""
	}
	if len(dates) == 0 && proposal.In != "" && proposal.Out != "" && strings.Contains(w, "dia ") {
		in, _ := parseQuoteDate(proposal.In)
		out, _ := parseQuoteDate(proposal.Out)
		padded := " " + w + " "
		months := strings.Fields("janeiro fevereiro marco abril maio junho julho agosto setembro outubro novembro dezembro")
		if strings.Contains(padded, " "+months[out.Month()-1]+" ") && in.Month() == out.Month() && strings.Contains(padded, fmt.Sprintf(" %d ", in.Day())) && strings.Contains(padded, fmt.Sprintf(" %d ", out.Day())) {
			dates = []string{in.Format("02/01"), out.Format("02/01")}
			if strings.Contains(padded, " "+out.Format("2006")+" ") {
				dates = []string{proposal.In, proposal.Out}
			}
		}
	}
	if len(dates) > 0 && (len(rs) > 0 || proposal.In != "" && !reviewDate.MatchString(text)) {
		return strings.Join(dates, " ") + " " + rest
	}
	return text
}

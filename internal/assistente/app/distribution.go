package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var repeatedRoom = regexp.MustCompile(`\b1 quarto (?:para |com |pra )?`)
var numberedRoom = regexp.MustCompile(`\bquarto (\d+) (?:para |com |pra )?`)
var deluxeRequest = regexp.MustCompile(`\bdeluxe\b`)
var deluxeOnly = regexp.MustCompile(`^(?:os |as |quero |prefiro |preferencia )?(?:quartos? )?deluxe$`)

func describedRoom(w string) (commercial.StayRoom, bool) {
	var r commercial.StayRoom
	if len(adultsRE.FindAllString(w, -1))+len(coupleRE.FindAllString(w, -1)) != 1 || len(kidsRE.FindAllString(w, -1)) > 1 {
		return r, false
	}
	r.Adults = quantity(adultsRE, w)
	if coupleRE.MatchString(w) {
		r.Adults = 2
	}
	n, ages := childInput(w, false)
	if r.Adults < 1 || r.Adults > 5 || n > 5-r.Adults || len(ages) > max(n, 0) {
		return r, false
	}
	if n >= 0 {
		r.Children = countPtr(n)
		r.Ages = ages
	}
	return r, true
}

// Split before normalizing away the boundary between one family's ages and the next room.
func listedRooms(raw string) ([]commercial.StayRoom, bool) {
	if negativeNumber.MatchString(raw) {
		return nil, false
	}
	w := words(raw)
	if twoFamilies.MatchString(trimPeriodConnector(w)) {
		return nil, false // localRooms already understands both family descriptions.
	}
	if rs, found := pairedDescriptions(w); found {
		return rs, true
	}
	labels := repeatedRoom.FindAllStringIndex(w, -1)
	if len(labels) < 2 {
		numbered := numberedRoom.FindAllStringSubmatchIndex(w, -1)
		if len(numbered) < 2 {
			return nil, false
		}
		labels = nil
		for i, m := range numbered {
			if w[m[2]:m[3]] != strconv.Itoa(i+1) {
				return nil, true
			}
			labels = append(labels, m[:2])
		}
	}
	if len(labels) > 6 {
		return nil, true
	}
	prefix := w[:labels[0][0]]
	if n := quantity(roomsRE, prefix); n >= 0 && n != len(labels) {
		return nil, true
	}
	var rs []commercial.StayRoom
	for i, m := range labels {
		end := len(w)
		if i+1 < len(labels) {
			end = labels[i+1][0]
		}
		r, ok := describedRoom(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(w[m[1]:end]), " e")))
		if !ok {
			return nil, true
		}
		rs = append(rs, r)
	}
	return rs, true
}

const splitStep = "PUBLIC_QUOTE_SPLIT"

type splitRequest struct {
	Adults, Children, Alternative int
	Ages                          []int
	Attempts                      int
}
type fetchRooms func(context.Context, omnibees.Search) (omnibees.Result, error)

func (a *App) splitTurn(ctx context.Context, s conversation.Session, p publicQuotePayload, text string, fetch fetchRooms) (commercial.QuoteReply, error) {
	req := p.Split
	w := words(text)
	if negativeNumber.MatchString(text) || (w == "nao" && req.Children >= 0) || w == "atendente" {
		return a.quoteHandoff(ctx, s)
	}
	if w == "saida" || w == "entrada" || w == "chegada" {
		return commercial.QuoteReply{Active: true, Exact: true}, nil
	}
	if w == "dia "+strings.SplitN(p.CheckOut, "/", 2)[0] || w == "chegada dia "+strings.SplitN(p.CheckIn, "/", 2)[0] {
		return a.saveSplit(ctx, s, p, fmt.Sprintf("Já anotei a entrada em %s e a saída em %s. %s", p.CheckIn, p.CheckOut, splitMissing(req)))
	}
	if dates, _ := commercial.StayInput(text); len(dates) > 0 {
		if len(dates) != 2 {
			return a.quoteHandoff(ctx, s)
		}
		in, ok := stayDate(dates[0], commercial.HotelToday(), true)
		out, ok2 := stayDate(dates[1], in.Format("02/01/2006"), false)
		if !ok || !ok2 || !out.After(in) || !publicCheckInAllowed(in, time.Now()) {
			return a.quoteHandoff(ctx, s)
		}
		p.CheckIn, p.CheckOut = in.Format("02/01/2006"), out.Format("02/01/2006")
	}
	if n := quantity(kidsRE, w); n >= 0 && req.Children >= 0 && n != req.Children {
		return a.quoteHandoff(ctx, s)
	}
	priorAlternative := req.Alternative
	if ad := quantity(adultsRE, w); ad > 0 && ad != req.Adults {
		req.Alternative = ad
	}
	conflict := req.Alternative > 0
	if req.Alternative > 0 && priorAlternative == req.Alternative {
		if w == strconv.Itoa(req.Alternative) || w == fmt.Sprintf("%d adultos", req.Alternative) {
			req.Adults = req.Alternative
			req.Alternative = 0
		} else if w == strconv.Itoa(req.Adults) || w == fmt.Sprintf("%d adultos", req.Adults) {
			req.Alternative = 0
		}
	}
	if req.Children > len(req.Ages) && (!conflict || ageRE.MatchString(w)) {
		if ages := naturalAges(w, req.Children); len(ages) == req.Children && !adultsRE.MatchString(w) && !roomsRE.MatchString(w) && !strings.Contains(w, "dia") && !strings.Contains(text, "/") {
			req.Ages = ages
		} else if ages := ageRE.FindAllString(w, -1); len(ages) == req.Children {
			req.Ages = naturalAges(strings.Join(ages, " "), req.Children)
		}
	}
	if req.Children < 0 {
		if n, ages := childInput(w, true); n >= 0 {
			req.Children = n
			req.Ages = ages
		}
	}
	if req.Adults > 30 || req.Children > 24 || req.Attempts >= 7 {
		return a.quoteHandoff(ctx, s)
	}
	prompt := fmt.Sprintf("Anotei %d adultos", req.Adults)
	if req.Children >= 0 {
		prompt += " e " + countLabel(req.Children, "criança")
	}
	prompt += ". Cada quarto comporta no máximo 5 pessoas, conforme a categoria. "
	if roomsRE.MatchString(w) && quantity(roomsRE, w) == 1 {
		prompt = "Um quarto não comporta o grupo. " + prompt
	}
	switch {
	case req.Alternative > 0:
		prompt = fmt.Sprintf("Você mencionou %d e depois %d adultos. Quantos adultos vão ao todo?", req.Adults, req.Alternative)
		if len(req.Ages) > 0 {
			prompt += " Já anotei as idades das crianças."
		}
	case req.Children < 0:
		prompt += childQuestion
	case len(req.Ages) != req.Children:
		prompt += "Qual a idade de cada criança? Vou verificar uma divisão entre quartos."
	case w == "sim" || w == "pode consultar" || w == "confirmo" || w == "pode ser":
		return a.checkSplit(ctx, s, p, fetch)
	default:
		prompt += "Posso consultar a disponibilidade para dividir o grupo entre quartos? Responda *sim* ou *atendente*."
	}
	req.Attempts++
	s.Type = splitStep
	return a.saveSplit(ctx, s, p, prompt)
}
func (a *App) checkSplit(ctx context.Context, s conversation.Session, p publicQuotePayload, fetch fetchRooms) (commercial.QuoteReply, error) {
	req := p.Split
	in, ok := parseQuoteDate(p.CheckIn)
	out, ok2 := parseQuoteDate(p.CheckOut)
	if !ok || !ok2 || !out.After(in) || !publicCheckInAllowed(in, time.Now()) || len(req.Ages) != req.Children {
		return a.quoteHandoff(ctx, s)
	}
	stop, err := commercial.StartSearch(ctx)
	if err != nil {
		return commercial.QuoteReply{}, err
	}
	defer stop()
	searchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Check each occupancy, including children, before proposing it. The final
	// quote performs a fresh search after the guest confirms the distribution.
	for count := max(2, (req.Adults+req.Children+4)/5); count <= min(6, req.Adults); count++ {
		rooms := make([]publicRoom, count)
		for i := 0; i < req.Adults; i++ {
			rooms[i%count].Adults++
		}
		for _, age := range req.Ages {
			j := 0
			for k, r := range rooms {
				if r.Adults+len(r.Ages) < rooms[j].Adults+len(rooms[j].Ages) {
					j = k
				}
			}
			rooms[j].Ages = append(rooms[j].Ages, age)
		}
		valid := true
		for _, r := range rooms {
			search, e := omnibees.NewSearch(in, out, r.Adults, r.Ages)
			if e != nil {
				return a.quoteHandoff(ctx, s)
			}
			result, e := fetch(searchCtx, search)
			if e != nil {
				var issue *omnibees.StayIssue
				if errors.As(e, &issue) && issue.Unavailable && issue.Minimum == 0 && !issue.ClosedArrival && !issue.ClosedDeparture {
					valid = false
					break
				}
				return a.quoteHandoff(ctx, s)
			}
			if !omnibees.ValidOffer(search, result) {
				return a.quoteHandoff(ctx, s)
			}
		}
		if valid {
			p.RoomData = rooms
			p.Rooms = count
			p.Split = nil
			p.PendingGuests = ""
			p.DraftRooms = nil
			return a.review(ctx, s, p, "Encontrei opções para cada ocupação. Essa divisão funciona para vocês? Responda *sim* para consultar os valores ou *corrigir*. A disponibilidade conjunta precisa ser confirmada.")
		}
	}
	return a.quoteHandoff(ctx, s)
}
func (a *App) saveSplit(ctx context.Context, s conversation.Session, p publicQuotePayload, prompt string) (commercial.QuoteReply, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return commercial.QuoteReply{}, err
	}
	s.Payload = string(data)
	return commercial.QuoteReply{Active: true, Exact: true, Text: prompt}, a.sessions.Save(ctx, s)
}
func subsetAges(ages, all []int) bool {
	counts := map[int]int{}
	for _, age := range all {
		counts[age]++
	}
	for _, age := range ages {
		counts[age]--
		if counts[age] < 0 {
			return false
		}
	}
	return true
}

func splitMissing(req *splitRequest) string {
	if req.Children < 0 {
		return childQuestion
	}
	if len(req.Ages) < req.Children {
		return "Falta a idade de cada criança."
	}
	return "Posso consultar uma divisão em quartos?"
}

var occupancyInPreference = regexp.MustCompile(`\b(?:[0-9]+|adultos?|casal|criancas?|filh[ao]s?|bebes?)\b`)
var roomPairDescription = regexp.MustCompile(`^(?:para |quero |preciso de )?2 quartos (?:sendo )?(?:1|o primeiro)(?: quarto)? (?:com |para |pra )?(.+?) (?:e )?(?:o )?(?:outr[oa]|segund[oa])(?: quarto)? (?:com |para |pra )?(.+)$`)
var adultsOnlyDescription = regexp.MustCompile(`^(?:(?:so|apenas) )?(?:[1-5] adultos?|(?:1 )?casal)$`)

// In a complete pair, a listed room like "outro com dois adultos" is
// an occupancy to review. A standalone adult count still needs a child question.
func pairedDescriptions(w string) ([]commercial.StayRoom, bool) {
	w = trimPeriodConnector(w)
	if i := strings.Index(w, " preferencia "); i >= 0 && !occupancyInPreference.MatchString(w[i:]) {
		w = w[:i]
	}
	parts := roomPairDescription.FindStringSubmatch(w)
	if parts == nil {
		return nil, false
	}
	var result []commercial.StayRoom
	for _, part := range parts[1:] {
		if roomsRE.MatchString(part) || peopleRE.MatchString(part) {
			return nil, true
		}
		r, ok := describedRoom(part)
		if !ok {
			return nil, true
		}
		if r.Children == nil && adultsOnlyDescription.MatchString(part) {
			r.Children = countPtr(0)
		}
		result = append(result, r)
	}
	return result, true
}

func requestedFeatures(w string) string {
	if strings.Contains(w, "nao ") {
		return ""
	}
	var features []string
	if strings.Contains(w, "reformad") {
		features = append(features, "quartos reformados")
	}
	front := strings.Contains(w, "frente para a praia") || strings.Contains(w, "frente pra praia") || strings.Contains(w, "frente para o mar")
	lateral := strings.Contains(w, "vista lateral")
	switch {
	case front && lateral && strings.Contains(w, " ou "):
		features = append(features, "de frente para a praia ou com vista lateral")
	case front:
		features = append(features, "de frente para a praia")
	case lateral:
		features = append(features, "com vista lateral")
	}
	return strings.Join(features, " ")
}

func (p publicQuotePayload) featureNotice() string {
	return "Preferência: " + p.RoomFeatures + ". A equipe precisa confirmar essas características."
}

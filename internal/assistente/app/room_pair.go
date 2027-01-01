package app

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"github.com/gadevsbr/tino/internal/assistente/utils"
)

const pairStep = "PUBLIC_QUOTE_PAIR"
const pairAdultsStep = "PUBLIC_QUOTE_PAIR_ADULTS"

var roomBed = regexp.MustCompile(`\b(quartos?) (?:de )?casal\b`)
var pairDescription = regexp.MustCompile(`\b(?:1 |uma |um )?(?:crianca |filh[oa] |menin[oa] )?(?:de |com )?(\d{1,2}) (anos?|meses|mes) (?:e )?(?:a |o )?outr[ao] (?:crianca )?(?:de |com )?(\d{1,2}) (anos?|meses|mes)\b`)

func describedPair(s string) []int {
	if negativeNumber.MatchString(s) {
		return nil
	}
	s = compoundAge.ReplaceAllString(s, "${1} anos")
	m := pairDescription.FindStringSubmatch(s)
	if m == nil || len(ageRE.FindAllString(s, -1)) != 2 {
		return nil
	}
	return naturalAges(m[1]+" "+m[2]+" "+m[3]+" "+m[4], 2)
}
func explicitPair(text string) []int {
	if negativeNumber.MatchString(text) {
		return nil
	}
	if n, ages := childInput(words(text), true); n == 2 && len(ages) == 2 {
		return ages
	}
	return naturalAges(text, 2)
}

func pairPrompt(ages []int) string {
	return fmt.Sprintf("Entendi *2 crianças*, de *%d e %d anos*. Elas ficam *juntas* no primeiro quarto ou *uma em cada* quarto? Responda *juntas* ou *uma em cada*.", ages[0], ages[1])
}
func (a *App) assignPair(ctx context.Context, s conversation.Session, p publicQuotePayload, text string) (commercial.QuoteReply, error) {
	w := utils.Normalize(text)
	if len(p.PairAges) != 2 {
		return a.saveDraftRoom(ctx, s, p, childDetailsPrompt)
	}
	if s.Type == pairStep {
		switch w {
		case "no mesmo", "as duas juntas no primeiro quarto", "ficam juntas", "as duas no primeiro quarto", "juntas", "juntos", "mesmo quarto", "no mesmo quarto", "as duas juntas", "as duas", "juntas no primeiro quarto", "no primeiro quarto", "as duas no mesmo quarto":
			if p.CurrentAdults+2 > 5 {
				return a.saveDraftRoom(ctx, s, p, "O quarto aceita até 5 pessoas. Para separar as crianças, responda *uma em cada*.")
			}
			p.CurrentAges, p.PairAges = p.PairAges, nil
			return a.advancePublicRoom(ctx, s, p)
		case "uma em cada um dos quartos", "uma por suite", "1 em cada quarto", "uma em cada", "um em cada", "uma em cada quarto", "uma em cada suite", "separadas", "separados", "uma por quarto", "1 em cada", "uma em cada um", "um casal em cada com uma crianca":
			if p.CurrentAdults > 4 {
				return a.saveDraftRoom(ctx, s, p, "O primeiro quarto já tem 5 adultos. Envie *cancelar* para redistribuir os hóspedes.")
			}
			p.Rooms = 2
			p.DraftRooms = nil
			s.Type = pairAdultsStep
			p.CurrentRoom = 2
			return a.saveDraftRoom(ctx, s, p, fmt.Sprintf("A criança de %d anos fica no primeiro quarto. Quantos *adultos* vão ficar com a de %d anos no *segundo quarto*?", p.PairAges[0], p.PairAges[1]))
		default:
			if ages := explicitPair(text); len(ages) == 2 {
				p.PairAges = ages
			}
			return a.saveDraftRoom(ctx, s, p, pairPrompt(p.PairAges))
		}
	}
	n, _ := strconv.Atoi(w)
	if w == "casal" || w == "um casal" || w == "outro casal" {
		n = 2
	}
	if strings.HasSuffix(w, " adulto") || strings.HasSuffix(w, " adultos") {
		n = quantity(adultsRE, words(w))
	}
	if n < 1 || n > 4 || negativeNumber.MatchString(text) {
		return a.saveDraftRoom(ctx, s, p, "Quantos *adultos* no quarto 2? Envie um número de 1 a 4.")
	}
	p.RoomData = []publicRoom{{Adults: p.CurrentAdults, Ages: []int{p.PairAges[0]}}, {Adults: n, Ages: []int{p.PairAges[1]}}}
	p.PairAges = nil
	p.CurrentAdults, p.CurrentRoom, p.ExpectedAges = 0, 2, 0
	p.CurrentAges = nil
	return a.review(ctx, s, p, "")
}

package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gadevsbr/tino/internal/assistente/hotelpolicy"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
	"github.com/gadevsbr/tino/internal/assistente/utils"
)

type publicRoom struct {
	Adults int   `json:"adults"`
	Ages   []int `json:"ages"`
}
type publicQuotePayload struct {
	RoomFeatures      string   `json:",omitempty"`
	Periods           []string `json:",omitempty"`
	ArrivalDay        string   `json:",omitempty"`
	AlternativeAdults int      `json:",omitempty"`
	FragmentAges      []int    `json:",omitempty"`

	Preference string
	Split      *splitRequest

	Days                                            *pendingDays `json:"days,omitempty"`
	PendingGuests                                   string
	PairAges                                        []int                 `json:"pair_ages,omitempty"`
	DraftRooms                                      []commercial.StayRoom `json:"draft_rooms,omitempty"`
	Edit                                            string
	EditRoom, EditChildren                          int
	Rooms, CurrentRoom, CurrentAdults, ExpectedAges int
	CheckIn, CheckOut                               string
	CurrentAges                                     []int
	RoomData                                        []publicRoom
	TotalAdults, TotalChildren                      int
	GroupAges                                       []int
	SuggestedDates                                  string
	SearchFailures                                  int
}

func publicQuoteKey(account, contact string) string {
	return "commercial:" + base64.RawURLEncoding.EncodeToString([]byte(account)) + ":" + base64.RawURLEncoding.EncodeToString([]byte(contact))
}
func (a *App) PublicQuote(ctx context.Context, account, contact, text string) (commercial.QuoteReply, error) {
	return a.publicQuote(ctx, account, contact, text, omnibees.FetchCommercial)
}
func (a *App) publicQuote(ctx context.Context, account, contact, text string, fetch func(context.Context, omnibees.Search) (omnibees.Result, error)) (commercial.QuoteReply, error) {
	if strings.TrimSpace(account) == "" || strings.TrimSpace(contact) == "" {
		return commercial.QuoteReply{}, errors.New("conta e contato obrigatórios")
	}
	key := publicQuoteKey(account, contact)
	normalized := strings.ToLower(strings.TrimSpace(text))
	if normalized == "orçamento" || normalized == "orcamento" {
		payload, _ := json.Marshal(publicQuotePayload{CurrentRoom: 1})
		err := a.sessions.Save(ctx, conversation.Session{User: key, Type: "PUBLIC_QUOTE_CHECKIN", Status: conversation.Active, Payload: string(payload)})
		return commercial.QuoteReply{DatePrompt: true, Text: "Qual o dia da sua *chegada* ao hotel e da sua *saída*?\nPode mandar as duas datas juntas.", Active: true}, err
	}
	session, active, err := a.sessions.Active(ctx, key)
	if err != nil {
		return commercial.QuoteReply{}, err
	}
	if !active && session.Status == "COMPLETED" && session.Type == "PUBLIC_QUOTE_SENT" && commercial.WantsCorrection(text) {
		session.Status = conversation.Active
		session.Type = reviewStep
		active = true
	}
	if !active || !strings.HasPrefix(session.Type, "PUBLIC_QUOTE_") {
		return commercial.QuoteReply{Text: "Envie orçamento para iniciar uma consulta."}, nil
	}
	if normalized == "cancelar" {
		session.Status = "COMPLETED"
		return commercial.QuoteReply{Text: "Orçamento cancelado."}, a.sessions.Save(ctx, session)
	}
	var p publicQuotePayload
	if err = json.Unmarshal([]byte(session.Payload), &p); err != nil {
		return commercial.QuoteReply{}, err
	}
	text = commercial.SeparateDateLabels(text)
	previousType, previousPayload := session.Type, session.Payload
	save := func(prompt string) (commercial.QuoteReply, error) {
		data, e := json.Marshal(p)
		if e != nil {
			return commercial.QuoteReply{}, e
		}
		session.Payload = string(data)
		if e = a.sessions.Save(ctx, session); e != nil {
			return commercial.QuoteReply{}, e
		}
		return commercial.QuoteReply{Progress: session.Type != previousType || session.Payload != previousPayload, Exact: true, DatePrompt: session.Type == "PUBLIC_QUOTE_CHECKOUT" || session.Type == "PUBLIC_QUOTE_ROOMS", Text: prompt, Active: true}, nil
	}
	w0 := words(text)
	if features := requestedFeatures(w0); features != "" {
		p.RoomFeatures = features
		if session.Type == reviewStep && !reviewDate.MatchString(text) && !adultsRE.MatchString(w0) && !kidsRE.MatchString(w0) {
			return a.review(ctx, session, p, "")
		}
	}
	if w0 == "quero 1 quarto interna" || w0 == "quero 1 quarto interno" {
		p.Preference = "interna"
		if session.Type == reviewStep {
			return a.review(ctx, session, p, "")
		}
		if session.Type == "PUBLIC_QUOTE_CHECKIN" && p.PendingGuests == "" && len(p.DraftRooms) == 0 {
			p.PendingGuests = "1 quarto"
			return save("Anotei a preferência por *suíte interna*. Quais as datas de entrada e saída?")
		}
	}
	if deluxeRequest.MatchString(w0) && !strings.Contains(w0, "nao") {
		p.Preference = "Deluxe"
	}
	if session.Type == splitStep && p.Split != nil {
		return a.splitTurn(ctx, session, p, text, fetch)
	}
	if deluxeOnly.MatchString(w0) {
		if session.Type == reviewStep {
			return a.review(ctx, session, p, "")
		}
		if p.CheckOut == "" {
			return save("Anotei a preferência por *Deluxe*. Quais são as datas de entrada e saída?")
		}
		if session.Type == "PUBLIC_QUOTE_ROOMS" {
			return save("Anotei a preferência por *Deluxe*. Quantos adultos e quartos?")
		}
	}
	if session.Type == pairStep || session.Type == pairAdultsStep {
		return a.assignPair(ctx, session, p, text)
	}
	if session.Type == "PUBLIC_QUOTE_ROOM_CHILDREN" || session.Type == "PUBLIC_QUOTE_ROOM_AGES" {
		if strings.TrimSpace(utils.Normalize(text)) == "" {
			return save("Não consegui ler a mensagem citada. Pode escrever a quantidade de quartos e quem fica em cada um, incluindo as idades das crianças?")
		}
		// A guest may correct a previously inferred single room mid-flow.
		if n := quantity(roomsRE, words(text)); n > 1 && n <= 6 && p.Rooms == 1 && len(p.RoomData) == 0 {
			p.Rooms = n
			p.DraftRooms = nil
			if len(explicitPair(text)) == 0 {
				p.ExpectedAges, p.CurrentAges = 0, nil
				session.Type = "PUBLIC_QUOTE_ROOM_CHILDREN"
				return save(roomPrompt(1, n, fmt.Sprintf("Anotei *%d quartos*. No primeiro, com %d adultos, quantas crianças ficarão e quais as idades?", n, p.CurrentAdults)))
			}
		}
	}
	if session.Type == reviewStep || session.Type == "PUBLIC_QUOTE_CHECKIN" || session.Type == "PUBLIC_QUOTE_CHECKOUT" {
		var question string
		text, question = p.dateFragment(text, session.Type == reviewStep)
		if question != "" {
			return save(question)
		}
		text, question = p.resolveDays(commercial.RelativeStayDates(text, time.Now()), session.Type == reviewStep)
		if question != "" {
			return save(question)
		}
	}
	if session.Type == "PUBLIC_QUOTE_CHECKIN" || session.Type == "PUBLIC_QUOTE_CHECKOUT" || session.Type == "PUBLIC_QUOTE_ROOMS" || session.Type == "PUBLIC_QUOTE_ROOM_ADULTS" && len(p.RoomData) == 0 {
		ds, rest := commercial.StayInput(text)
		if session.Type == "PUBLIC_QUOTE_CHECKIN" || session.Type == "PUBLIC_QUOTE_CHECKOUT" {
			if len(ds) == 0 {
				if question := p.guestFragment(text); question != "" {
					return save(question)
				}
			} else if len(p.FragmentAges) > 0 {
				fragment := strings.TrimSuffix(strings.TrimSuffix(utils.Normalize(rest), " a"), " de")
				if ordinalAge.MatchString(fragment) && p.guestFragment(fragment) != "" {
					text = strings.Join(ds, " ")
				}
			}
		}
		if rs, multi := listedRooms(rest); multi {
			if len(rs) == 0 {
				return save("Pode separar os quartos em linhas, com os adultos, as crianças e as idades em cada um?")
			}
			p.DraftRooms = rs
			p.PendingGuests = ""
			p.Rooms = len(rs)
			if p.CheckOut != "" {
				return a.nextRoom(ctx, session, p)
			}
			text = strings.Join(ds, " ")
		}
	}
	if session.Type == reviewStep {
		return a.editReview(ctx, session, p, text, fetch)
	}
	if session.Type == "PUBLIC_QUOTE_CONFIRM_PACKAGE" || session.Type == "PUBLIC_QUOTE_SUGGEST_STAY" {
		if p.Rooms == 0 {
			session.Type = "PUBLIC_QUOTE_CHECKIN"
			return save("Envie a *chegada* e a *saída* para conferir as regras atuais.")
		}
		return a.review(ctx, session, p, "")
	}
	if session.Type == "PUBLIC_QUOTE_ROOM_AGES" {
		remaining := p.ExpectedAges - len(p.CurrentAges)
		pair := explicitPair(text)
		if len(pair) == 2 && p.CurrentRoom == 1 && p.Rooms <= 2 && p.ExpectedAges == 1 && len(p.CurrentAges) == 0 {
			p.PairAges = pair
			session.Type = pairStep
			return save(pairPrompt(pair))
		}
		if len(pair) == 2 && p.ExpectedAges == 2 && p.CurrentAdults+2 <= 5 {
			p.CurrentAges = pair
			return a.advancePublicRoom(ctx, session, p)
		}
		if len(pair) > remaining || len(ageRE.FindAllString(compoundAge.ReplaceAllString(utils.Normalize(text), "${1} anos"), -1)) > remaining {
			p.CurrentAges = nil
			p.ExpectedAges = 0
			session.Type = "PUBLIC_QUOTE_ROOM_CHILDREN"
			return save(roomPrompt(p.CurrentRoom, p.Rooms, "Recebi mais idades que o esperado. Informe a quantidade e as idades das crianças *deste quarto*."))
		}
		if ages := naturalAges(text, remaining); len(ages) > 0 {
			p.CurrentAges = append(p.CurrentAges, ages...)
			return a.advancePublicRoom(ctx, session, p)
		}
	}
	if session.Type == "PUBLIC_QUOTE_GROUP_AGES" {
		if ages := naturalAges(text, p.TotalChildren); len(ages) > 0 {
			p.GroupAges = ages
			return a.review(ctx, session, p, "")
		}
	}
	collectingRooms := session.Type == "PUBLIC_QUOTE_ROOMS" || session.Type == "PUBLIC_QUOTE_ROOM_ADULTS" && p.Rooms == 1
	if session.Type == "PUBLIC_QUOTE_CHECKIN" || session.Type == "PUBLIC_QUOTE_CHECKOUT" || collectingRooms {
		if collectingRooms && p.PendingGuests != "" {
			if _, err := strconv.Atoi(strings.TrimSpace(text)); err == nil {
				text += " adultos"
			}
			if peopleRE.MatchString(p.PendingGuests) {
				text = p.PendingGuests + " " + text
			} else {
				text = text + " " + p.PendingGuests
			}
			p.PendingGuests = ""
		}
		text = a.intake(ctx, &p, text)
		if len(p.DraftRooms) > 0 {
			if collectingRooms {
				p.Rooms = len(p.DraftRooms)
				return a.nextRoom(ctx, session, p)
			}
			if ds, _ := commercial.StayInput(text); len(ds) == 0 {
				if p.CheckIn != "" {
					return save("Qual é a data de *saída*?")
				}
				return save("Quais são as datas de *entrada* e *saída*?")
			}
		}
	}
	fromDates := false
	if session.Type == "PUBLIC_QUOTE_CHECKIN" || session.Type == "PUBLIC_QUOTE_CHECKOUT" {
		dates, rest := commercial.StayInput(text)
		w := words(rest)
		if adultsRE.MatchString(w) || coupleRE.MatchString(w) || roomsRE.MatchString(w) || kidsRE.MatchString(w) || peopleRE.MatchString(w) || (kidsRE.MatchString(p.PendingGuests) && ageRE.MatchString(w)) {
			p.PendingGuests = strings.TrimSpace(p.PendingGuests + " " + w)
			if len(dates) == 0 {
				if p.CheckIn != "" {
					return save("Qual é a data de *saída*?")
				}
				return save("Qual o dia da sua *chegada* e da sua *saída*?")
			}
		}
		if len(dates) > 2 {
			return save("Recebi mais de duas datas. Envie só a *chegada* e a *saída*, nessa ordem.")
		}
		if len(dates) > 0 {
			in, ok := parseQuoteDate(p.CheckIn)
			if len(dates) == 2 || session.Type == "PUBLIC_QUOTE_CHECKIN" {
				in, ok = stayDate(dates[0], commercial.HotelToday(), true)
				if !ok || !publicCheckInAllowed(in, time.Now()) {
					return save("Confira a *chegada*. Informe uma data válida a partir de hoje.")
				}
				p.CheckIn = in.Format("02/01/2006")
				if len(dates) == 1 {
					session.Type = "PUBLIC_QUOTE_CHECKOUT"
					return save(fmt.Sprintf("Sua *chegada* é dia *%s*. Qual é a data da *saída*, o dia em que você vai embora?", p.CheckIn))
				}
			}
			out, valid := stayDate(dates[len(dates)-1], p.CheckIn, false)
			if !ok || !valid || !out.After(in) {
				session.Type = "PUBLIC_QUOTE_CHECKOUT"
				return save(fmt.Sprintf("Você chega em *%s*. A *saída* precisa ser depois da chegada. Se ficar uma noite, a saída será em *%s*. Que dia você vai embora?", p.CheckIn, in.AddDate(0, 0, 1).Format("02/01/2006")))
			}
			p.CheckOut = out.Format("02/01/2006")
			session.Type = "PUBLIC_QUOTE_ROOMS"
			text, p.PendingGuests = p.PendingGuests, ""
			fromDates = true
			if len(p.DraftRooms) > 0 {
				p.Rooms = len(p.DraftRooms)
				return a.nextRoom(ctx, session, p)
			}
			if text == "" {
				return save(stayDates(in, out))
			}
		}
	}
	w := words(text)
	if session.Type == "PUBLIC_QUOTE_ROOMS" || session.Type == "PUBLIC_QUOTE_ROOM_ADULTS" || session.Type == "PUBLIC_QUOTE_GROUP_ADULTS" {
		rooms := quantity(roomsRE, w)
		adults := quantity(adultsRE, w)
		if adults < 0 && (coupleRE.MatchString(w) || w == "so nos 2") {
			adults = 2
		}
		if negativeNumber.MatchString(text) || len(adultsRE.FindAllString(w, -1)) > 1 || len(roomsRE.FindAllString(w, -1)) > 1 {
			return save("Confira as quantidades de adultos e quartos.")
		}
		if total := quantity(peopleRE, w); total >= 0 && adults >= 0 && rooms <= 1 {
			n := quantity(kidsRE, w)
			if adults > total || n >= 0 && adults+n != total {
				return save("Confira a quantidade de hóspedes. O total precisa bater com a soma de adultos e crianças. Quantos adultos e crianças vão se hospedar?")
			}
		}
		if adults < 0 && rooms <= 1 && kidsRE.MatchString(w) && !peopleRE.MatchString(w) && session.Type == "PUBLIC_QUOTE_ROOMS" {
			p.PendingGuests = w
			return save("Quantos *adultos* vão se hospedar com as crianças?")
		}
		if adults < 0 && peopleRE.MatchString(w) && rooms < 1 {
			if collectingRooms {
				p.PendingGuests = peopleRE.FindString(w)
			}
			return save("Quantos são *adultos*? Se houver *crianças*, inclua as idades.")
		}
		if (session.Type == "PUBLIC_QUOTE_ROOMS" || session.Type == "PUBLIC_QUOTE_ROOM_ADULTS" && p.Rooms == 1) && rooms <= 1 && rooms != 0 && adults > 0 && len(p.RoomData) == 0 {
			n, ages := childInput(w, false)
			if adults+max(n, 0) > 5 {
				p.Split = &splitRequest{Adults: adults, Children: n, Ages: ages, Alternative: p.AlternativeAdults}
				p.AlternativeAdults = 0
				return a.splitTurn(ctx, session, p, "", fetch)
			}
		}
		if session.Type == "PUBLIC_QUOTE_ROOMS" {
			if rooms == 0 || rooms > 50 {
				return save("Informe a quantidade de quartos, de 1 a 50.")
			}
			if rooms > 0 || adults >= 0 {
				p.Rooms = max(1, rooms)
				session.Type = "PUBLIC_QUOTE_ROOM_ADULTS"
				if rooms > 6 {
					session.Type = "PUBLIC_QUOTE_GROUP_ADULTS"
					if adults < 0 {
						return save("Quantos *adultos* no grupo?")
					}
				} else if rooms > 1 || adults < 0 {
					return save(roomPrompt(1, p.Rooms, adultQuestion))
				}
			} else if fromDates {
				return save("Quantos *adultos* e *quartos*? Ex.: 2 adultos, 1 quarto.")
			}
		}
		if adults >= 0 {
			if session.Type == "PUBLIC_QUOTE_GROUP_ADULTS" {
				if adults < 1 || adults > 300 {
					return save("Informe de 1 a 300 adultos.")
				}
				p.TotalAdults = adults
				session.Type = "PUBLIC_QUOTE_GROUP_CHILDREN"
			} else {
				if adults < 1 || adults > 5 {
					return save("Cada quarto aceita até 5 pessoas. Quantos adultos ficarão neste quarto?")
				}
				p.CurrentAdults = adults
				session.Type = "PUBLIC_QUOTE_ROOM_CHILDREN"
			}
		}
	}
	if session.Type == "PUBLIC_QUOTE_ROOM_CHILDREN" || session.Type == "PUBLIC_QUOTE_GROUP_CHILDREN" {
		group := session.Type == "PUBLIC_QUOTE_GROUP_CHILDREN"
		together := adultsRE.MatchString(w) || coupleRE.MatchString(w)
		if negativeNumber.MatchString(text) {
			return save(childDetailsPrompt)
		}
		if strings.Contains(w, "so nos 2") && ((!group && p.CurrentAdults != 2) || (group && p.TotalAdults != 2)) {
			return save("Você informou outra quantidade de adultos. Quantas crianças vão se hospedar? Você poderá corrigir os adultos no resumo.")
		}
		n, ages := childInput(w, !together)
		if !group && p.Rooms == 2 && p.CurrentRoom == 1 && n == 2 && len(ages) == 2 && !strings.Contains(w, "neste quarto") {
			p.PairAges = ages
			session.Type = pairStep
			return save(pairPrompt(p.PairAges))
		}
		if n >= 0 {
			if group {
				if n > 100 {
					return save("Informe até 100 crianças no grupo.")
				}
				p.TotalChildren = n
				p.GroupAges = ages
				if n == len(ages) {
					return a.review(ctx, session, p, "")
				}
				session.Type = "PUBLIC_QUOTE_GROUP_AGES"
			} else {
				if n > 5-p.CurrentAdults {
					return save(fmt.Sprintf("Cada quarto aceita até 5 pessoas. Com %d adultos, cabem até %d crianças. Quantas crianças ficarão neste quarto?", p.CurrentAdults, 5-p.CurrentAdults))
				}
				p.ExpectedAges = n
				p.CurrentAges = ages
				if n == len(ages) {
					return a.advancePublicRoom(ctx, session, p)
				}
				session.Type = "PUBLIC_QUOTE_ROOM_AGES"
				if len(ages) > 0 {
					return save("Qual a *idade* da criança que falta?")
				}
			}
			if n == 1 {
				return save("Qual a *idade* da criança?")
			}
			return save(fmt.Sprintf("Quais as *idades* das %d crianças? Envie juntas, separadas por vírgula.", n))
		}
		if together {
			return save(childQuestion)
		}
		if w == "sim" || w == "s" || w == "tem" || w == "tenho" {
			return save(childDetailsPrompt)
		}
	}
	if question := commercial.OccupancyClarification(session.Type, text); question != "" {
		return commercial.QuoteReply{Text: roomPrompt(p.CurrentRoom, p.Rooms, question), Active: true}, nil
	}
	if a.guestAssistant != nil && session.Type != "PUBLIC_QUOTE_GROUP_AGES" {
		canonical := false
		if strings.Contains(session.Type, "CHECKIN") || strings.Contains(session.Type, "CHECKOUT") {
			_, canonical = parseQuoteDate(text)
		} else {
			_, e := strconv.Atoi(strings.TrimSpace(text))
			canonical = e == nil
		}
		if !canonical {
			text = commercial.NormalizeDialogue(ctx, a.guestAssistant, commercial.DialogueRequest{Step: session.Type, Message: text, Prompt: session.Type + "\nDados já confirmados: " + session.Payload})
		}
		if text == "atendente" || text == "sair" {
			session.Status = "COMPLETED"
			reply := "Tudo bem, encerrei este orçamento. Quando precisar, é só me chamar."
			if text == "atendente" {
				reply = "Vou encaminhar sua conversa para nossa equipe continuar por aqui."
			}
			return commercial.QuoteReply{Text: reply, Handoff: text == "atendente"}, a.sessions.Save(ctx, session)
		}
	}
	switch session.Type {
	case "PUBLIC_QUOTE_CHECKIN":
		date, ok := parseQuoteDate(text)
		if !ok || !publicCheckInAllowed(date, time.Now()) {
			return commercial.QuoteReply{Text: "Qual é a data da sua *chegada* ao hotel? Envie dia, mês e ano, a partir de hoje.", Active: true, Exact: true}, nil
		}
		p.CheckIn = date.Format("02/01/2006")
		session.Type = "PUBLIC_QUOTE_CHECKOUT"
		return save(fmt.Sprintf("Sua *chegada* é dia *%s*.\nQual é a data da *saída*, o dia em que você vai embora?", p.CheckIn))
	case "PUBLIC_QUOTE_CHECKOUT":
		date, ok := parseQuoteDate(text)
		checkIn, _ := parseQuoteDate(p.CheckIn)
		if !ok || !date.After(checkIn) {
			return commercial.QuoteReply{Text: fmt.Sprintf("Você chega em *%s*. A *saída* é o dia em que você vai embora.\nSe ficar uma noite, por exemplo, a saída será em *%s*. Que dia você vai embora?", p.CheckIn, checkIn.AddDate(0, 0, 1).Format("02/01/2006")), Active: true, Exact: true}, nil
		}
		p.CheckOut = date.Format("02/01/2006")
		session.Type = "PUBLIC_QUOTE_ROOMS"
		return save(stayDates(checkIn, date))
	case "PUBLIC_QUOTE_ROOMS":
		n, e := strconv.Atoi(strings.TrimSpace(text))
		if e != nil || n < 1 || n > 50 {
			return commercial.QuoteReply{Text: "Informe a quantidade de quartos, de 1 a 50.", Active: true}, nil
		}
		p.Rooms = n
		if p.Rooms > 6 {
			session.Type = "PUBLIC_QUOTE_GROUP_ADULTS"
			return save("Quantos adultos participarão do grupo no total?")
		}
		session.Type = "PUBLIC_QUOTE_ROOM_ADULTS"
		return save(roomPrompt(p.CurrentRoom, p.Rooms, adultQuestion))
	case "PUBLIC_QUOTE_GROUP_ADULTS":
		n, e := strconv.Atoi(strings.TrimSpace(text))
		if e != nil || n < 1 || n > 300 {
			return commercial.QuoteReply{Text: "Informe a quantidade total de adultos, de 1 a 300.", Active: true}, nil
		}
		p.TotalAdults = n
		session.Type = "PUBLIC_QUOTE_GROUP_CHILDREN"
		return save(childQuestion)
	case "PUBLIC_QUOTE_GROUP_CHILDREN":
		n, e := strconv.Atoi(strings.TrimSpace(text))
		if e != nil || n < 0 || n > 100 {
			return commercial.QuoteReply{Text: "Informe a quantidade total de crianças, de 0 a 100.", Active: true}, nil
		}
		p.TotalChildren = n
		if n == 0 {
			return a.review(ctx, session, p, "")
		}
		session.Type = "PUBLIC_QUOTE_GROUP_AGES"
		return save("Informe as idades das crianças separadas por vírgula. Ex.: 2, 7, 12.")
	case "PUBLIC_QUOTE_GROUP_AGES":
		ages, ok := parseAges(text, p.TotalChildren)
		if !ok {
			return commercial.QuoteReply{Text: fmt.Sprintf("Informe exatamente %d idade(s), de 0 a 17 anos, separadas por vírgula.", p.TotalChildren), Active: true}, nil
		}
		p.GroupAges = ages
		return a.review(ctx, session, p, "")
	case "PUBLIC_QUOTE_ROOM_ADULTS":
		n, e := strconv.Atoi(strings.TrimSpace(text))
		if e != nil || n < 1 || n > 5 {
			return commercial.QuoteReply{Text: "Informe de 1 a 5 adultos para este quarto.", Active: true}, nil
		}
		p.CurrentAdults = n
		session.Type = "PUBLIC_QUOTE_ROOM_CHILDREN"
		return save(roomPrompt(p.CurrentRoom, p.Rooms, childQuestion))
	case "PUBLIC_QUOTE_ROOM_CHILDREN":
		n, e := strconv.Atoi(strings.TrimSpace(text))
		if e != nil || n < 0 || n+p.CurrentAdults > 5 {
			return commercial.QuoteReply{Text: fmt.Sprintf("Informe de 0 a %d crianças para este quarto.", 5-p.CurrentAdults), Active: true}, nil
		}
		p.ExpectedAges = n
		p.CurrentAges = nil
		if n == 0 {
			return a.advancePublicRoom(ctx, session, p)
		}
		session.Type = "PUBLIC_QUOTE_ROOM_AGES"
		return save(roomPrompt(p.CurrentRoom, p.Rooms, fmt.Sprintf("Qual a idade da criança 1 de %d?", n)))
	case "PUBLIC_QUOTE_ROOM_AGES":
		age, e := strconv.Atoi(strings.TrimSpace(text))
		if e != nil || age < 0 || age > 17 {
			return commercial.QuoteReply{Text: "Informe somente a idade da criança, de 0 a 17 anos.", Active: true}, nil
		}
		p.CurrentAges = append(p.CurrentAges, age)
		if len(p.CurrentAges) < p.ExpectedAges {
			return save(roomPrompt(p.CurrentRoom, p.Rooms, fmt.Sprintf("Qual a idade da criança %d de %d?", len(p.CurrentAges)+1, p.ExpectedAges)))
		}
		return a.advancePublicRoom(ctx, session, p)
	default:
		return commercial.QuoteReply{}, fmt.Errorf("etapa pública de orçamento inválida: %s", session.Type)
	}
}
func (a *App) advancePublicRoom(ctx context.Context, session conversation.Session, p publicQuotePayload) (commercial.QuoteReply, error) {
	p.RoomData = append(p.RoomData, publicRoom{Adults: p.CurrentAdults, Ages: append([]int(nil), p.CurrentAges...)})
	p.CurrentAdults, p.ExpectedAges, p.CurrentAges = 0, 0, nil
	return a.nextRoom(ctx, session, p)
}
func (a *App) nextRoom(ctx context.Context, session conversation.Session, p publicQuotePayload) (commercial.QuoteReply, error) {
	for len(p.RoomData) < len(p.DraftRooms) {
		r := p.DraftRooms[len(p.RoomData)]
		p.CurrentRoom = len(p.RoomData) + 1
		p.CurrentAdults = r.Adults
		if r.Children == nil {
			session.Type = "PUBLIC_QUOTE_ROOM_CHILDREN"
			return a.saveDraftRoom(ctx, session, p, childQuestion)
		}
		if len(r.Ages) < *r.Children {
			p.ExpectedAges = *r.Children
			p.CurrentAges = r.Ages
			session.Type = "PUBLIC_QUOTE_ROOM_AGES"
			missing := p.ExpectedAges - len(p.CurrentAges)
			prompt := "Qual é a *idade* da criança que falta?"
			if missing > 1 {
				prompt = fmt.Sprintf("Quais são as *idades* das %d crianças que faltam?", missing)
			}
			return a.saveDraftRoom(ctx, session, p, prompt)
		}
		p.RoomData = append(p.RoomData, publicRoom{Adults: r.Adults, Ages: r.Ages})
		p.CurrentAdults = 0
	}
	p.DraftRooms = nil
	if len(p.RoomData) < p.Rooms {
		p.CurrentRoom = len(p.RoomData) + 1
		session.Type = "PUBLIC_QUOTE_ROOM_ADULTS"
		return a.saveDraftRoom(ctx, session, p, adultQuestion)
	}
	return a.review(ctx, session, p, "")
}
func (a *App) saveDraftRoom(ctx context.Context, session conversation.Session, p publicQuotePayload, prompt string) (commercial.QuoteReply, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return commercial.QuoteReply{}, err
	}
	session.Payload = string(data)
	if err := a.sessions.Save(ctx, session); err != nil {
		return commercial.QuoteReply{}, err
	}
	return commercial.QuoteReply{Text: roomPrompt(p.CurrentRoom, p.Rooms, prompt), Active: true, Exact: true}, nil
}
func (a *App) finishPublicRooms(ctx context.Context, session conversation.Session, p publicQuotePayload, fetch func(context.Context, omnibees.Search) (omnibees.Result, error)) (commercial.QuoteReply, error) {
	checkIn, _ := parseQuoteDate(p.CheckIn)
	checkOut, _ := parseQuoteDate(p.CheckOut)
	if p.Rooms != len(p.RoomData) || p.Rooms < 1 || !checkOut.After(checkIn) || !publicCheckInAllowed(checkIn, time.Now()) {
		return a.quoteHandoff(ctx, session)
	}
	for _, room := range p.RoomData {
		if room.Adults < 1 || room.Adults+len(room.Ages) > 5 || hotelpolicy.Allocate(room.Ages).Review {
			return a.quoteHandoff(ctx, session)
		}
	}
	uncertain := false
	stop, err := commercial.StartSearch(ctx)
	if err != nil {
		return commercial.QuoteReply{}, err
	}
	defer stop()
	messages := make([]string, 0, len(p.RoomData))
	var issues []string
	categories := []omnibees.Category{}
	plan := &commercial.QuotePlan{CheckIn: p.CheckIn, CheckOut: p.CheckOut, Rooms: make([]commercial.QuoteRoom, 0, len(p.RoomData))}
	seen := map[string]bool{}
	for i, room := range p.RoomData {
		search, err := omnibees.NewSearch(checkIn, checkOut, room.Adults, room.Ages)
		if err != nil {
			return commercial.QuoteReply{}, err
		}
		result, err := fetch(ctx, search)
		configuration := roomConfiguration(room)
		if err != nil && !errors.Is(err, omnibees.ErrNoPrices) && ctx.Err() == nil {
			result, err = fetch(ctx, search)
		}
		if err != nil || len(result.Categories) == 0 {
			var issue *omnibees.StayIssue
			if !errors.As(err, &issue) {
				uncertain = true
			}
			problem, dates := stayProblem(err, p)
			if len(p.RoomData) == 1 {
				p.SuggestedDates = dates
			}
			issues = append(issues, fmt.Sprintf("Quarto %d: %s", i+1, problem))
			continue
		}
		if !omnibees.ValidOffer(search, result) {
			return a.quoteHandoff(ctx, session)
		}
		if p.Preference != "" {
			sort.SliceStable(result.Categories, func(i, j int) bool {
				return strings.Contains(result.Categories[i].Name, p.Preference) && !strings.Contains(result.Categories[j].Name, p.Preference)
			})
			if !strings.Contains(result.Categories[0].Name, p.Preference) {
				configuration += "\nA consulta não retornou a preferência " + p.Preference + ". Veja as opções para esta ocupação."
			}
		}
		plan.Rooms = append(plan.Rooms, commercial.QuoteRoom{Adults: room.Adults, Ages: append([]int(nil), room.Ages...), Categories: append([]omnibees.Category(nil), result.Categories...)})
		messages = append(messages, fmt.Sprintf("*Quarto %d — %s*\n%s", i+1, configuration, omnibees.FormatCategories(search, result.Categories)))
		for _, category := range result.Categories {
			if !seen[category.Key] {
				seen[category.Key] = true
				categories = append(categories, category)
			}
		}
	}
	if uncertain {
		p.SearchFailures++
		if p.SearchFailures >= 2 {
			return a.quoteHandoff(ctx, session)
		}
	} else {
		p.SearchFailures = 0
	}
	if len(issues) > 0 {
		if p.SuggestedDates != "" {
			return a.review(ctx, session, p, issues[0]+"\n\nPosso consultar *"+p.SuggestedDates+"*? Responda *sim* para revisar as novas datas, envie outro período ou digite *atendente*.")
		}
		return a.review(ctx, session, p, strings.Join(issues, "\n")+"\nEnvie *tentar novamente*, *alterar datas* ou *atendente*. Mantive os dados da hospedagem.")
	}
	session.Status = "COMPLETED"
	session.Type = "PUBLIC_QUOTE_SENT"
	data, err := json.Marshal(p)
	if err != nil {
		return commercial.QuoteReply{}, err
	}
	session.Payload = string(data)
	if err := a.sessions.Save(ctx, session); err != nil {
		return commercial.QuoteReply{}, err
	}
	intro := fmt.Sprintf("Encontrei opções para sua hospedagem de %s a %s. Os valores por quarto são para o período inteiro.", p.CheckIn, p.CheckOut)
	if p.RoomFeatures != "" {
		intro += "\n" + p.featureNotice()
	}
	return commercial.QuoteReply{Exact: true, Text: intro, Messages: messages, Categories: categories, Plan: plan}, nil
}
func (a *App) finishGroupQuote(ctx context.Context, session conversation.Session, p publicQuotePayload) (commercial.QuoteReply, error) {
	session.Status = "COMPLETED"
	if err := a.sessions.Save(ctx, session); err != nil {
		return commercial.QuoteReply{}, err
	}
	ages := "nenhuma"
	if len(p.GroupAges) > 0 {
		parts := make([]string, len(p.GroupAges))
		for i, age := range p.GroupAges {
			parts[i] = strconv.Itoa(age)
		}
		ages = strings.Join(parts, ", ")
	}
	details := fmt.Sprintf("SOLICITAÇÃO DE ORÇAMENTO DE GRUPO\nQuartos: %d\nPeríodo: %s a %s\nAdultos: %d\nCrianças: %d\nIdades: %s", p.Rooms, p.CheckIn, p.CheckOut, p.TotalAdults, p.TotalChildren, ages)
	return commercial.QuoteReply{Text: "Sua solicitação foi encaminhada ao setor de grupos. Em breve enviaremos o orçamento por aqui.", GroupRequest: details, Exact: true}, nil
}
func roomPrompt(current, total int, prompt string) string {
	return fmt.Sprintf("*Quarto %d de %d*\n%s", current, total, prompt)
}
func roomConfiguration(room publicRoom) string {
	children := "sem crianças"
	if len(room.Ages) > 0 {
		parts := make([]string, len(room.Ages))
		for i, age := range room.Ages {
			parts[i] = countLabel(age, "ano")
		}
		children = countLabel(len(room.Ages), "criança") + " (" + strings.Join(parts, ", ") + ")"
	}
	return countLabel(room.Adults, "adulto") + ", " + children
}
func parseAges(text string, expected int) ([]int, bool) {
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == ' ' })
	if len(parts) != expected {
		return nil, false
	}
	ages := make([]int, len(parts))
	for i, part := range parts {
		age, err := strconv.Atoi(part)
		if err != nil || age < 0 || age > 17 {
			return nil, false
		}
		ages[i] = age
	}
	return ages, true
}
func publicCheckInAllowed(date, now time.Time) bool {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		location = time.FixedZone("America/Sao_Paulo", -3*60*60)
	}
	return date.Format("2006-01-02") >= now.In(location).Format("2006-01-02")
}

func stayDates(in, out time.Time) string {
	return fmt.Sprintf("*Chegada:* %s\n*Saída:* %s\n*%s*\n\nQuantos *adultos* e *quartos*? Ex.: 2 adultos, 1 quarto.", in.Format("02/01/2006"), out.Format("02/01/2006"), countLabel(int(out.Sub(in).Hours()/24), "diária"))
}

func (a *App) quoteHandoff(ctx context.Context, s conversation.Session) (commercial.QuoteReply, error) {
	s.Status = "COMPLETED"
	return commercial.QuoteReply{Exact: true, Handoff: true, Text: "A equipe de reservas precisa conferir a ocupação e as condições antes de informar o valor. Vou encaminhar seu atendimento."}, a.sessions.Save(ctx, s)
}

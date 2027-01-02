package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gadevsbr/tino/internal/assistente/hotelpolicy"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
	"github.com/gadevsbr/tino/internal/assistente/utils"
)

const reviewStep = "PUBLIC_QUOTE_REVIEW"
const editHelp = "O que deseja corrigir? Envie *chegada*, *saída*, quartos, adultos, crianças ou idades. Para vários quartos, indique qual deles. Ex.: “quarto 2, 3 adultos”. Envie *resumo* para conferir."

func (a *App) review(ctx context.Context, s conversation.Session, p publicQuotePayload, note string) (commercial.QuoteReply, error) {
	s.Type = reviewStep

	data, err := json.Marshal(p)
	if err != nil {
		return commercial.QuoteReply{}, err
	}
	s.Payload = string(data)
	if err = a.sessions.Save(ctx, s); err != nil {
		return commercial.QuoteReply{}, err
	}
	return commercial.QuoteReply{Text: summary(p, note), Active: true, Exact: true}, nil
}

func summary(p publicQuotePayload, note string) string {
	in, _ := parseQuoteDate(p.CheckIn)
	out, _ := parseQuoteDate(p.CheckOut)
	nights := int(out.Sub(in).Hours() / 24)
	var b strings.Builder
	fmt.Fprintf(&b, "*Confira sua hospedagem*\n*Chegada:* %s\n*Saída:* %s\nDiárias: %d • Quartos: %d\n", p.CheckIn, p.CheckOut, nights, p.Rooms)
	if p.Preference != "" {
		fmt.Fprintf(&b, "Preferência: %s\n", p.Preference)
	}
	if p.RoomFeatures != "" {
		b.WriteString(p.featureNotice() + "\n")
	}
	if p.Rooms > 6 {
		fmt.Fprintf(&b, "Grupo: %s\n", roomConfiguration(publicRoom{p.TotalAdults, p.GroupAges}))
	} else {
		for i, r := range p.RoomData {
			fmt.Fprintf(&b, "Quarto %d: %s\n", i+1, roomConfiguration(r))
			if note := hotelpolicy.Note(r.Ages); note != "" {
				fmt.Fprintf(&b, "  • %s\n", note)
			}
		}
	}
	if note == "" {
		action := "consultar os valores e a disponibilidade"
		if p.Rooms > 6 {
			action = "encaminhar o pedido ao setor de grupos"
		}
		note = "Posso " + action + "? Responda *sim* ou *corrigir*. Você também pode escrever o que mudou."
	}
	return b.String() + "\n" + note
}

var (
	childDetails   = regexp.MustCompile(`\b(\d+) criancas? (?:de |com )?([0-9 ]+(?:e [0-9 ]+)?) anos?$`)
	reviewRoom     = regexp.MustCompile(`\bquarto (\d+)\b`)
	negativeNumber = regexp.MustCompile(`-\s*\d`)
	reviewNumber   = regexp.MustCompile(`\b\d+\b`)
	reviewDate     = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})(?:/(\d{4}))?\b`)
)

func correctedDate(raw, ref string) (time.Time, bool) {
	base, _ := parseQuoteDate(ref)
	day, month, year := 0, int(base.Month()), base.Year()
	if m := reviewDate.FindStringSubmatch(raw); m != nil {
		day, _ = strconv.Atoi(m[1])
		month, _ = strconv.Atoi(m[2])
		if m[3] != "" {
			year, _ = strconv.Atoi(m[3])
		}
	} else {
		if strings.Contains(raw, "/") {
			return time.Time{}, false
		}
		fields := reviewNumber.FindAllString(raw, -1)
		if len(fields) != 1 {
			return time.Time{}, false
		}
		day, _ = strconv.Atoi(fields[0])
	}
	return parseQuoteDate(fmt.Sprintf("%02d/%02d/%04d", day, month, year))
}

func (a *App) editReview(ctx context.Context, s conversation.Session, p publicQuotePayload, raw string, fetch func(context.Context, omnibees.Search) (omnibees.Result, error)) (commercial.QuoteReply, error) {
	text := utils.Normalize(raw)
	if p.SuggestedDates != "" {
		switch text {
		case "sim", "confirmo", "confirmar", "ok", "pode ser", "sim pode ser", "pode consultar", "sim pode consultar":
			raw = p.SuggestedDates
			text = utils.Normalize(raw)
		case "nao":
			text = "alterar datas"
		}
		p.SuggestedDates = ""
	}
	show := func(note string) (commercial.QuoteReply, error) { return a.review(ctx, s, p, note) }
	done := func() (commercial.QuoteReply, error) {
		p.Edit = ""
		p.EditRoom = 0
		p.EditChildren = 0
		return show("")
	}
	if p.Rooms > 1 && len(p.RoomData) == p.Rooms && coupleCorrection.MatchString(words(raw)) {
		for _, room := range p.RoomData {
			if len(room.Ages) > 3 {
				return a.quoteHandoff(ctx, s)
			}
		}
		for i := range p.RoomData {
			p.RoomData[i].Adults = 2
		}
		p.Edit, p.EditRoom, p.EditChildren = "", 0, 0
		return show("Anotei um casal por quarto e mantive as crianças nas suítes indicadas. Posso consultar os valores? Responda *sim* ou *corrigir*.")
	}
	switch text {
	case "resumo", "voltar", "desfazer edicao":
		return done()
	case "nao", "corrigir", "alterar", "editar", "mudar":
		p.EditChildren = 0
		p.Edit = ""
		p.EditRoom = 0
		return show(editHelp)
	case "sim", "confirmo", "confirmar", "sim confirmo", "sim pode consultar", "pode consultar", "pode enviar", "tudo certo", "esta correto", "esta certo", "ok", "sim esta certo", "sim esta correto", "sim tudo certo", "tentar novamente":
		if p.Edit != "" {
			return show("Ainda falta concluir a correção. Envie o novo valor ou *voltar* para manter os dados acima.")
		}
		in, _ := parseQuoteDate(p.CheckIn)
		if !publicCheckInAllowed(in, time.Now()) {
			p.Edit = "entrada"
			return show("A entrada ficou no passado. Qual é a nova data de entrada?")
		}
		if p.Rooms > 6 {
			return a.finishGroupQuote(ctx, s, p)
		}
		return a.finishPublicRooms(ctx, s, p, fetch)
	}
	if negativeNumber.MatchString(raw) {
		return show("Confira os números informados. Use DD/MM/AAAA para datas e valores sem sinal para quantidades.")
	}
	dates := reviewDate.FindAllString(raw, -1)
	if len(dates) == 2 {
		in, ok := correctedDate(dates[0], p.CheckIn)
		out, ok2 := correctedDate(dates[1], p.CheckOut)
		if !ok || !ok2 || !publicCheckInAllowed(in, time.Now()) || !out.After(in) {
			return show("Confira as datas. A *saída* deve ser depois da *chegada*. Envie as duas datas em DD/MM/AAAA.")
		}
		p.CheckIn = in.Format("02/01/2006")
		p.CheckOut = out.Format("02/01/2006")
		return done()
	}
	if len(dates) > 2 {
		return show("Envie apenas as datas de entrada e saída.")
	}
	if p.Rooms <= 6 && len(p.RoomData) == p.Rooms {
		w := words(raw)
		if p.Rooms < 6 && w == fmt.Sprintf("quarto %d", p.Rooms+1) {
			p.Rooms++
			p.Edit, p.EditRoom, p.EditChildren = "", 0, 0
			return a.nextRoom(ctx, s, p)
		}
		if m := numberedRoom.FindStringSubmatchIndex(w); m != nil && len(numberedRoom.FindAllString(w, -1)) == 1 {
			idx, _ := strconv.Atoi(w[m[2]:m[3]])
			part := w[m[1]:]
			if idx > 0 && idx <= min(p.Rooms+1, 6) {
				if room, ok := describedRoom(part); ok && room.Children != nil && len(room.Ages) == *room.Children {
					updated := publicRoom{Adults: room.Adults, Ages: room.Ages}
					if idx == p.Rooms+1 {
						p.RoomData = append(p.RoomData, updated)
						p.Rooms++
					} else {
						p.RoomData[idx-1] = updated
					}
					p.Edit, p.EditRoom, p.EditChildren = "", 0, 0
					return show(fmt.Sprintf("Quarto %d anotado. Posso consultar os valores e a disponibilidade? Responda *sim* ou *corrigir*.", idx))
				}
				if idx == p.Rooms+1 {
					p.Rooms++
					p.Edit = ""
					p.EditRoom = 0
					if room, ok := describedRoom(part); ok {
						p.DraftRooms = make([]commercial.StayRoom, idx)
						p.DraftRooms[idx-1] = room
					}
					return a.nextRoom(ctx, s, p)
				}
			}
		}
		if p.Rooms > 1 && p.EditRoom == 0 && strings.Contains(w, "tentar novamente") && kidsRE.MatchString(w) {
			n, ages := childInput(w, false)
			match := -1
			for i, r := range p.RoomData {
				if len(r.Ages) > n && n == len(ages) && n > 0 && subsetAges(ages, r.Ages) {
					if match != -1 {
						match = -1
						break
					}
					match = i
				}
			}
			if match >= 0 {
				p.RoomData[match].Ages = ages
				return done()
			}
		}
	}
	if len(reviewRoom.FindAllString(text, -1)) > 1 {
		return show("Vamos ajustar um quarto por vez. Qual é o primeiro?")
	}
	field := p.Edit
	if m := reviewRoom.FindStringSubmatch(text); m != nil && p.Rooms <= 6 {
		n, _ := strconv.Atoi(m[1])
		if n < 1 || n > p.Rooms {
			return show("Esse quarto não consta no resumo. Informe um quarto da lista.")
		}
		if n != p.EditRoom && p.EditRoom != 0 {
			p.EditChildren = 0
		}
		p.EditRoom = n
		text = reviewRoom.ReplaceAllString(text, "")
	}
	switch {
	case strings.Contains(text, "entrada") || strings.Contains(text, "check in") || strings.Contains(text, "chegada"):
		field = "entrada"
	case strings.Contains(text, "saida") || strings.Contains(text, "check out"):
		field = "saída"
	case strings.Contains(text, "data") || strings.Contains(text, "periodo"):
		field = "datas"
	case strings.Contains(text, "mais um quarto") || strings.Contains(text, "mais 1 quarto"):
		text = strconv.Itoa(p.Rooms + 1)
		field = "quartos"
	case strings.Contains(text, "quarto"):
		field = "quartos"
	case strings.Contains(text, "adult") && strings.Contains(text, "crianc"):
		return show("Para corrigir, informe uma mudança de cada vez. Comece pelos adultos.")
	case strings.Contains(text, "adult") || strings.Contains(text, "casal"):
		field = "adultos"
	case strings.Contains(text, "idade") || strings.Contains(text, "anos"):
		field = "idades"
	case strings.Contains(text, "crianc"):
		field = "crianças"
	}
	if field == "" {
		if p.EditRoom != 0 {
			return show(fmt.Sprintf("Quarto %d selecionado. Deseja corrigir adultos, crianças ou idades?", p.EditRoom))
		}
		return show(editHelp)
	}
	p.Edit = field
	if field == "datas" {
		return show("Envie a nova *chegada* e a nova *saída* em DD/MM/AAAA.")
	}
	if field == "entrada" || field == "saída" {
		ref := p.CheckIn
		if field == "saída" {
			ref = p.CheckOut
		}
		d, ok := correctedDate(raw, ref)
		if !ok {
			label := field
			if label == "entrada" {
				label = "chegada"
			}
			return show("Qual a nova data de *" + label + "*? Envie dia, mês e ano.")
		}
		in, _ := parseQuoteDate(p.CheckIn)
		out, _ := parseQuoteDate(p.CheckOut)
		if field == "entrada" {
			in = d
		} else {
			out = d
		}
		if !publicCheckInAllowed(in, time.Now()) || !out.After(in) {
			return show("A *chegada* não pode estar no passado e a *saída* precisa ser posterior à chegada. Envie a data correta ou as duas datas juntas.")
		}
		p.CheckIn = in.Format("02/01/2006")
		p.CheckOut = out.Format("02/01/2006")
		return done()
	}
	nums := reviewNumber.FindAllString(text, -1)
	if strings.Contains(text, "casal") {
		nums = []string{"2"}
	}
	if strings.Contains(text, "sem crianca") {
		nums = []string{"0"}
	}
	if field == "quartos" {
		if len(nums) != 1 {
			return show("Quantos quartos deseja ao todo?")
		}
		n, _ := strconv.Atoi(nums[0])
		if n < 1 || n > 50 {
			return show("Informe de 1 a 50 quartos.")
		}
		old := p.Rooms
		p.Rooms = n
		p.Edit = ""
		p.EditRoom = 0
		if n > 6 {
			if old <= 6 {
				p.TotalAdults = 0
				p.GroupAges = nil
				for _, r := range p.RoomData {
					p.TotalAdults += r.Adults
					p.GroupAges = append(p.GroupAges, r.Ages...)
				}
				p.TotalChildren = len(p.GroupAges)
			}
			return done()
		}
		if old > 6 {
			p.RoomData = nil
		}
		if n <= len(p.RoomData) {
			p.RoomData = p.RoomData[:n]
			return done()
		}
		return a.nextRoom(ctx, s, p)
	}
	group := p.Rooms > 6
	if !group && p.Rooms > 1 && p.EditRoom == 0 {
		if len(nums) == 1 && strings.TrimSpace(text) == nums[0] {
			room, _ := strconv.Atoi(nums[0])
			if room > 0 && room <= p.Rooms {
				p.EditRoom = room
				return show(fmt.Sprintf("Quarto %d selecionado. Informe o novo valor para %s.", room, field))
			}
		}
		return show("Qual quarto deseja alterar? Envie, por exemplo, “quarto 2, 3 adultos”.")
	}
	i := max(p.EditRoom-1, 0)
	r := publicRoom{p.TotalAdults, p.GroupAges}
	if !group {
		if i >= len(p.RoomData) {
			return show("Confira o número do quarto ou peça *atendente*.")
		}
		r = p.RoomData[i]
	}
	if field == "idades" {
		if match := childDetails.FindStringSubmatch(text); match != nil {
			count, _ := strconv.Atoi(match[1])
			if count < 1 || count > 100 || (!group && r.Adults+count > 5) {
				return show("Confira a quantidade de crianças e a capacidade do quarto.")
			}
			nums = reviewNumber.FindAllString(match[2], -1)
			p.EditChildren = count
		}
	}
	if len(nums) == 0 {
		return show("Informe o novo valor para " + field + ". Para manter os dados atuais, envie *voltar*.")
	}
	n, _ := strconv.Atoi(nums[0])
	if field != "idades" && len(nums) != 1 {
		return show("Informe apenas o novo número de " + field + ".")
	}
	switch field {
	case "adultos":
		if n < 1 || n > 300 || (!group && n+len(r.Ages) > 5) {
			return show("Confira o total de adultos. Cada quarto aceita de 1 a 5 pessoas, incluindo crianças.")
		}
		r.Adults = n
	case "crianças":
		if n > 100 || (!group && r.Adults+n > 5) {
			return show("Confira a quantidade de crianças. O limite por quarto é de 5 pessoas.")
		}
		if n == len(r.Ages) {
			return done()
		}
		if n > 0 {
			p.Edit = "idades"
			p.EditChildren = n
			if n == 1 {
				return show("Informe a idade da criança, de 0 a 17 anos.")
			}
			return show(fmt.Sprintf("Informe as %d idades, de 0 a 17 anos, separadas por vírgula.", n))
		}
		r.Ages = nil
	case "idades":
		expected := p.EditChildren
		if expected == 0 {
			expected = len(r.Ages)
		}
		if expected == 0 {
			return show("Informe primeiro a quantidade, por exemplo “1 criança”.")
		}
		ages, ok := parseAges(strings.Join(nums, ","), expected)
		if !ok || (!group && r.Adults+len(ages) > 5) {
			return show(fmt.Sprintf("Informe %d idade(s) de 0 a 17 anos. Confira o limite do quarto.", expected))
		}
		r.Ages = ages
	}
	if group {
		p.TotalAdults = r.Adults
		p.GroupAges = r.Ages
		p.TotalChildren = len(r.Ages)
	} else {
		p.RoomData[i] = r
	}
	return done()
}

func countLabel(n int, unit string) string {
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

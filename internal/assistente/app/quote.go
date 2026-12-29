package app

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
)

type quotePayload struct {
	CheckIn  string `json:"check_in"`
	CheckOut string `json:"check_out"`
	Adults   int    `json:"adults"`
	Children int    `json:"children"`
	Ages     []int  `json:"ages"`
	Confirmed bool  `json:"confirmed"`
	Link      string `json:"link,omitempty"`
	Discount  int    `json:"discount,omitempty"`
}

func parseQuoteDate(text string) (time.Time, bool) {
	text = strings.TrimSpace(text)
	date, err := time.Parse("02/01/2006", text)
	return date, err == nil && date.Format("02/01/2006") == text
}

func (a *App) handleQuoteSession(ctx context.Context, session conversation.Session, text string) (string, error) {
	if strings.EqualFold(strings.TrimSpace(text), "cancelar") {
		session.Status = "COMPLETED"
		return "Orçamento cancelado.", a.sessions.Save(ctx, session)
	}
	var p quotePayload
	if err := json.Unmarshal([]byte(session.Payload), &p); err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	switch session.Type {
	case "QUOTE_CONFIRM_PACKAGE":
		normalized := strings.ToLower(strings.TrimSpace(text))
		if normalized == "sim" || normalized == "confirmar" || normalized == "confirmo" {
			p.Confirmed = true
			return a.finishQuote(ctx, session, p)
		}
		session.Status = "COMPLETED"
		return "Orçamento cancelado. Quando quiser, envie orçamento de novo.", a.sessions.Save(ctx, session)
	case "QUOTE_CHECKIN":
		date, ok := parseQuoteDate(text)
		if !ok {
			return "Data inválida. Envie o check-in em DD/MM/AAAA.", nil
		}
		p.CheckIn = date.Format("02/01/2006")
		session.Type = "QUOTE_CHECKOUT"
		return a.saveQuoteStep(ctx, session, p, "Qual a data de check-out? Envie DD/MM/AAAA.")
	case "QUOTE_CHECKOUT":
		date, ok := parseQuoteDate(text)
		checkIn, _ := parseQuoteDate(p.CheckIn)
		if !ok || !date.After(checkIn) {
			return "Check-out inválido. Informe uma data posterior ao check-in em DD/MM/AAAA.", nil
		}
		p.CheckOut = date.Format("02/01/2006")
		session.Type = "QUOTE_ADULTS"
		return a.saveQuoteStep(ctx, session, p, "Quantos adultos? Envie um número de 1 a 5.")
	case "QUOTE_ADULTS":
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 5 {
			return "Informe de 1 a 5 adultos.", nil
		}
		p.Adults = n
		session.Type = "QUOTE_CHILDREN"
		return a.saveQuoteStep(ctx, session, p, fmt.Sprintf("Quantas crianças? Envie de 0 a %d.", min(4, 5-n)))
	case "QUOTE_CHILDREN":
		n, err := strconv.Atoi(text)
		if err != nil || n < 0 || n > 4 || n+p.Adults > 5 {
			return fmt.Sprintf("Informe de 0 a %d crianças (máximo de 5 hóspedes no total).", min(4, 5-p.Adults)), nil
		}
		p.Children = n
		if n == 0 {
			return a.finishQuote(ctx, session, p)
		}
		session.Type = "QUOTE_AGES"
		return a.saveQuoteStep(ctx, session, p, fmt.Sprintf("Qual a idade da criança 1 de %d? Envie de 0 a 17 anos.", n))
	case "QUOTE_AGES":
		age, err := strconv.Atoi(text)
		if err != nil || age < 0 || age > 17 {
			return "Informe somente a idade da criança, de 0 a 17 anos.", nil
		}
		p.Ages = append(p.Ages, age)
		if len(p.Ages) < p.Children {
			return a.saveQuoteStep(ctx, session, p, fmt.Sprintf("Qual a idade da criança %d de %d?", len(p.Ages)+1, p.Children))
		}
		return a.finishQuote(ctx, session, p)
	}
	return "", fmt.Errorf("etapa de orçamento inválida: %s", session.Type)
}

func (a *App) saveQuoteStep(ctx context.Context, session conversation.Session, p quotePayload, prompt string) (string, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	session.Payload = string(data)
	if err := a.sessions.Save(ctx, session); err != nil {
		return "", err
	}
	return prompt, nil
}

func (a *App) finishQuote(ctx context.Context, session conversation.Session, p quotePayload) (string, error) {
	checkIn, _ := parseQuoteDate(p.CheckIn)
	checkOut, _ := parseQuoteDate(p.CheckOut)
	if label, min, needs := packageRule(checkIn, checkOut); needs && !p.Confirmed {
		session.Type = "QUOTE_CONFIRM_PACKAGE"
		return a.saveQuoteStep(ctx, session, p, packagePrompt(label, min, checkIn, checkOut))
	}
	var search omnibees.Search
	var err error
	if p.Link != "" {
		search, err = omnibees.ParseLink(p.Link, p.Discount)
	} else {
		search, err = omnibees.NewSearch(checkIn, checkOut, p.Adults, p.Ages)
	}
	if err != nil {
		return "❌ Dados do orçamento inválidos: " + err.Error(), nil
	}
	session.Status = "COMPLETED"
	if err := a.sessions.Save(ctx, session); err != nil {
		return "", err
	}
	quote, err := a.quoteFetch(ctx, search)
	if err != nil {
		return "❌ Não consegui consultar os valores totais na OmniBees agora. Nenhum preço foi estimado. Envie orçamento para tentar de novo.", nil
	}
	if label, _, _ := packageRule(checkIn, checkOut); label != "" {
		quote = "*" + label + "*\n\n" + quote
	}
	return quote, nil
}

var (
	oneShotDateRE     = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})/(\d{4})\b`)
	oneShotAdultsRE   = regexp.MustCompile(`(?i)(\d+)\s*adultos?`)
	oneShotChildrenRE = regexp.MustCompile(`(?i)(\d+)\s*crian[çc]as?`)
	oneShotAgesRE     = regexp.MustCompile(`(?i)(\d{1,2})\s*anos?`)
)

// oneShotQuoteSteps turns "orçamento 2 adultos 1 criança 09 anos 30/12/2026 a
// 04/01/2027" into the guided session answers, in order. No child stated
// means zero children.
func oneShotQuoteSteps(message string) []string {
	dates := oneShotDateRE.FindAllStringSubmatch(message, -1)
	adults := oneShotAdultsRE.FindStringSubmatch(message)
	if len(dates) < 2 || adults == nil {
		return nil
	}
	format := func(d []string) string {
		day, _ := strconv.Atoi(d[1])
		month, _ := strconv.Atoi(d[2])
		return fmt.Sprintf("%02d/%02d/%s", day, month, d[3])
	}
	steps := []string{format(dates[0]), format(dates[1]), adults[1]}
	children := "0"
	if m := oneShotChildrenRE.FindStringSubmatch(message); m != nil {
		children = m[1]
	}
	steps = append(steps, children)
	if children != "0" {
		for _, age := range oneShotAgesRE.FindAllStringSubmatch(message, -1) {
			steps = append(steps, age[1])
		}
	}
	return steps
}

// packageRule returns the package label and minimum nights for special dates:
// check-in 30/12 or 31/12 = PACOTE REVEILLON (min 4); January weekends
// (Fri/Sat/Sun check-in) = PACOTE START (min 2). needs is true when the stay
// is shorter than the minimum and needs a second confirmation.
func packageRule(checkIn, checkOut time.Time) (string, int, bool) {
	nights := int(checkOut.Sub(checkIn).Hours() / 24)
	if checkIn.Month() == time.December && (checkIn.Day() == 30 || checkIn.Day() == 31) {
		return fmt.Sprintf("PACOTE REVEILLON %d", checkIn.Year()+1), 4, nights < 4
	}
	if checkIn.Month() == time.January {
		switch checkIn.Weekday() {
		case time.Friday, time.Saturday, time.Sunday:
			return fmt.Sprintf("PACOTE START %d", checkIn.Year()), 2, nights < 2
		}
	}
	return "", 0, false
}

func packagePrompt(label string, min int, checkIn, checkOut time.Time) string {
	nights := int(checkOut.Sub(checkIn).Hours() / 24)
	return fmt.Sprintf("*%s*\n\n⚠️ Atenção: para este período o pacote mínimo é de %02d diárias, e o orçamento pedido tem %d diária(s) (%s a %s).\n\nQuer que eu envie o orçamento mesmo assim? Responda *sim* para confirmar ou *cancelar*.", label, min, nights, checkIn.Format("02/01/2006"), checkOut.Format("02/01/2006"))
}

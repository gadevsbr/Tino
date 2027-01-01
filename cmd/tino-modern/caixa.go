package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/cash"
)

var confcaixaRE = regexp.MustCompile(`confcaixa/(\d+)`)
var moveDateRE = regexp.MustCompile(`^(\d{2})/(\d{2})/(\d{2,4})`)

// cashSheet handles /caixa: first time asks for the open cash link, then
// pulls the analytical report and renders one detailed sheet per day.
func (a *App) cashSheet(ctx context.Context, link string) ([]string, [][]byte, string, error) {
	runtime := a.hotel
	if runtime == nil {
		return nil, nil, "", fmt.Errorf("motor do hotel ainda não iniciou")
	}
	path := filepath.Join(runtime.dataDir, "caixa-link.json")
	cashID := 0
	if m := confcaixaRE.FindStringSubmatch(link); m != nil {
		cashID, _ = strconv.Atoi(m[1])
		data, _ := json.Marshal(map[string]int{"id": cashID})
		_ = os.WriteFile(path, data, 0o600)
	} else if raw, err := os.ReadFile(path); err == nil {
		var saved map[string]int
		if json.Unmarshal(raw, &saved) == nil {
			cashID = saved["id"]
		}
	}
	if cashID == 0 {
		return nil, nil, "💰 Me manda o link do caixa aberto (o endereço com /sistema/confcaixa/…) que eu guardo e gero as folhas. Nas próximas é só /caixa.", nil
	}
	cfg, password, err := runtime.bitz.Credentials(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	report, err := bitz.NewBrowserRunner().CashReport(ctx, cfg, password, cashID)
	if err != nil {
		return nil, nil, "", fmt.Errorf("não consegui puxar o caixa %d: %v. Se o caixa trocou, manda /caixa com o link novo", cashID, err)
	}
	days, opening, undated := splitCashReport(report, time.Now())
	if len(days) == 0 {
		return nil, nil, "", fmt.Errorf("relatório do caixa %d veio sem movimentações com data", cashID)
	}
	var net int64
	var names []string
	savedDays := 0
	var pdfs [][]byte
	for _, day := range days {
		date := day.Date
		pdf, err := cash.PDF(day, time.Local)
		if err != nil {
			return nil, nil, "", err
		}
		if saved, err := runtime.cash.ReplaceImportedDay(ctx, day, cash.BitzActor); err != nil {
			return nil, nil, "", fmt.Errorf("erro ao salvar caixa de %s: %w", date, err)
		} else if saved {
			savedDays++
		}
		net += day.NetCents()
		t, _ := time.Parse("2006-01-02", date)
		names = append(names, t.Format("02-01-2006")+".pdf")
		pdfs = append(pdfs, pdf)
	}
	caption := fmt.Sprintf("💰 Caixa %s (aberto em %s): %d folha(s), uma por dia. Salvo no analítico: %d dia(s).", report.Code, report.Opened, len(pdfs), savedDays)
	pending := cash.Day{Exits: undated}
	caption += fmt.Sprintf("\nAbertura do caixa Bitz: %s. Movimento líquido dos dias: %s.", cash.Money(opening), cash.Money(net))
	if len(undated) > 0 {
		caption += fmt.Sprintf("\n%d despesa(s) sem data no Bitz (%s), descontadas só no consolidado, fora do painel diário.", len(undated), cash.Money(pending.ExitTotal()))
	}
	caption += "\nSaldo consolidado do Bitz: " + cash.Money(opening+net-pending.ExitTotal())
	return names, pdfs, caption, nil
}

// The Bitz opening belongs to the whole report, never to a payment method.
func splitCashReport(report bitz.CashReport, now time.Time) ([]cash.Day, int64, []cash.Movement) {
	opening := int64(0)
	for _, row := range report.Rows {
		if strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(row[0]), ":"), "saldo inicial") {
			opening = parseBRL(row[1])
		}
	}
	days := map[string]*cash.Day{}
	var undated []cash.Movement
	for _, move := range report.Moves {
		if len(move.Cells) < 3 {
			continue
		}
		value := parseBRL(move.Cells[len(move.Cells)-1])
		desc := moveDescription(move)
		expense := move.Section == "Despesas"
		if expense && value < 0 {
			value = -value
		}
		m := moveDateRE.FindStringSubmatch(strings.TrimSpace(move.Cells[0]))
		if m == nil && expense {
			undated = append(undated, cash.Movement{Kind: "saida", Method: "DINHEIRO", Description: desc + " (sem data no Bitz)", Cents: value})
			continue
		}

		if m == nil {
			continue
		}
		year := m[3]
		if len(year) == 2 {
			year = "20" + year
		}
		date := year + "-" + m[2] + "-" + m[1]
		day := days[date]
		if day == nil {
			day = &cash.Day{Date: date}
			days[date] = day
		}
		if expense {
			day.Exits = append(day.Exits, cash.Movement{Kind: "saida", Description: desc, Cents: value})
			continue
		}
		day.Entries = append(day.Entries, cash.Movement{Kind: "entrada", Method: moveMethod(move.Cells), Description: desc, Cents: value})
	}
	dates := make([]string, 0, len(days))
	for date := range days {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	if len(dates) == 0 {
		return nil, opening, undated
	}
	ordered := make([]cash.Day, 0, len(dates))
	balance := opening
	for _, date := range dates {
		day := days[date]
		day.Bitz = true
		day.OpeningCents = balance
		balance = day.FinalCents()
		ordered = append(ordered, *day)
	}
	// An open register can have no transactions today.
	if today := now.Format("2006-01-02"); report.Closed == "" && dates[len(dates)-1] < today {
		ordered = append(ordered, cash.Day{Date: today, Bitz: true, OpeningCents: balance})
	}
	return ordered, opening, undated
}

func moveMethod(cells []string) string {
	text := strings.ToUpper(strings.Join(cells, " "))
	switch {
	case strings.Contains(text, "PIX"):
		return "PIX"
	case strings.Contains(text, "DINHEIRO"):
		return "DINHEIRO"
	case strings.Contains(text, "DEPÓSITO") || strings.Contains(text, "DEPOSITO") || strings.Contains(text, "TRANSFER"):
		return "PIX"
	default:
		return "CARTAO"
	}
}

func moveDescription(move bitz.CashMove) string {
	cells := move.Cells
	uh := ""
	for _, cell := range cells {
		if regexp.MustCompile(`^\d{3}-`).MatchString(cell) {
			uh = " qto " + cell[:3]
		}
	}
	section := move.Section
	if section == "" {
		section = "Recebimento"
	}
	if section == "Despesas" && len(cells) >= 3 {
		return cells[len(cells)-2]
	}
	return section + uh
}

func parseBRL(value string) int64 {
	negative := strings.Contains(value, "-")
	value = strings.NewReplacer("R$", "", "BRL", "", ".", "", ",", ".", " ", "", "-", "").Replace(value)
	f, _ := strconv.ParseFloat(value, 64)
	cents := int64(f*100 + 0.5)
	if negative {
		return -cents
	}
	return cents
}

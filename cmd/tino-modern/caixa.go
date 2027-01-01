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
	days, opening, undated, err := splitCashReport(report, time.Now())
	if err != nil {
		return nil, nil, "", err
	}
	if len(days) == 0 && len(undated) == 0 {
		return nil, nil, "", fmt.Errorf("relatório do caixa %d veio sem movimentações com data", cashID)
	}
	closing := opening
	var received, withdrawn int64
	var expenses []cash.Expense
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
		closing = day.FinalCents()
		for _, m := range day.Exits {
			expenses = append(expenses, cash.NewExpense(day.Date, cashID, m))
		}
		received += day.MethodTotal("DINHEIRO")
		withdrawn += day.CashExitTotal()
		t, _ := time.Parse("2006-01-02", date)
		names = append(names, t.Format("02-01-2006")+".pdf")
		pdfs = append(pdfs, pdf)
	}
	caption := fmt.Sprintf("💰 Caixa %s (aberto em %s): %d folha(s), uma por dia. Salvo no analítico: %d dia(s).", report.Code, report.Opened, len(days), savedDays)
	pending := cash.Day{Exits: undated}
	caption += fmt.Sprintf("\n*Dinheiro em espécie*\nAbertura: %s\nEntradas: %s\nSaídas datadas: %s\nFechamento das folhas: %s", cash.Money(opening), cash.Money(received), cash.Money(withdrawn), cash.Money(closing))
	if len(undated) > 0 {
		caption += fmt.Sprintf("\n%d despesa(s) sem data (%s no total). Somente %s em dinheiro descontados no consolidado.\n*Dinheiro após despesas sem data: %s*", len(undated), cash.Money(pending.ExitTotal()), cash.Money(pending.CashExitTotal()), cash.Money(closing-pending.CashExitTotal()))
	}
	for _, m := range undated {
		expenses = append(expenses, cash.NewExpense("", cashID, m))
	}
	if len(expenses) > 0 {
		detail, err := cash.ExpensesPDF(cashID, expenses, closing)
		if err != nil {
			return nil, nil, "", err
		}
		names = append(names, fmt.Sprintf("Despesas-caixa-%d.pdf", cashID))
		pdfs = append(pdfs, detail)
		caption += fmt.Sprintf("\n📎 Despesas e estornos: %d lançamento(s) no PDF detalhado.", len(expenses))
	}
	if warning := expenseWarning(report); warning != "" {
		caption += "\n⚠️ " + warning + " Confira o Bitz. A lista de despesas sem data do painel foi preservada."
	} else if err := runtime.cash.ReplaceUndated(ctx, cashID, undated); err != nil {
		return nil, nil, "", fmt.Errorf("salvar despesas sem data: %w", err)
	}
	return names, pdfs, caption, nil
}

// Carry only physical cash from the Bitz opening to subsequent days.
func splitCashReport(report bitz.CashReport, now time.Time) ([]cash.Day, int64, []cash.Movement, error) {
	opening := int64(0)
	var generic, physical string
	for _, row := range report.Rows {
		label := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(row[0]), ":")))
		switch label {
		case "saldo inicial", "saldo de abertura":
			generic = row[1]
		case "saldo inicial em dinheiro", "saldo de abertura em dinheiro", "saldo inicial (dinheiro)", "saldo inicial - dinheiro", "saldo inicial (em dinheiro)":
			physical = row[1]
		}
	}
	if physical != "" {
		generic = physical
	}
	if generic != "" {
		var ok bool
		opening, ok = parseBRL(generic)
		if !ok {
			return nil, 0, nil, fmt.Errorf("saldo inicial ilegível no Bitz. Confira o relatório antes de importar")
		}
	}
	days := map[string]*cash.Day{}
	var undated []cash.Movement
	for index, move := range report.Moves {
		if len(move.Cells) < 3 {
			continue
		}
		value, ok := parseBRL(move.Cells[len(move.Cells)-1])
		if !ok {
			date := "sem data"
			if match := moveDateRE.FindString(strings.TrimSpace(move.Cells[0])); match != "" {
				date = match
			}
			return nil, 0, nil, fmt.Errorf("valor ilegível no movimento %d do Bitz (%s). Confira o relatório. Nenhum dia foi alterado", index+1, date)
		}
		desc := moveDescription(move)
		expense := move.Section == "Despesas"
		method := moveMethod(move.Cells)
		if expense {
			method = "DINHEIRO"
			for _, cell := range move.Cells[:len(move.Cells)-1] {
				switch strings.ToUpper(strings.TrimSpace(cell)) {
				case "PIX", "TRANSFERÊNCIA", "TRANSFERENCIA", "DEPÓSITO", "DEPOSITO":
					method = "PIX"
				case "CARTAO", "CARTÃO", "CRÉDITO", "DÉBITO", "CARTÃO DE CRÉDITO", "CARTÃO DE DÉBITO":
					method = "CARTAO"
				}
			}
		}
		if expense && value < 0 {
			value = -value
		}
		m := moveDateRE.FindStringSubmatch(strings.TrimSpace(move.Cells[0]))
		if m == nil && expense && value != 0 {
			undated = append(undated, cash.Movement{Kind: "saida", Method: method, Description: desc, Cents: value})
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
		// A zero row still identifies a business date, but is not a transaction.
		if value == 0 {
			continue
		}
		if value < 0 {
			expense = true
			value = -value
			desc = "Estorno " + method + " - " + desc
		}
		if expense {
			day.Exits = append(day.Exits, cash.Movement{Kind: "saida", Method: method, Description: desc, Cents: value})
			continue
		}
		day.Entries = append(day.Entries, cash.Movement{Kind: "entrada", Method: method, Description: desc, Cents: value})
	}
	dates := make([]string, 0, len(days))
	for date := range days {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	if len(dates) == 0 {
		return nil, opening, undated, nil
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
	return ordered, opening, undated, nil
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
		var parts []string
		for _, v := range cells[1 : len(cells)-1] {
			switch strings.ToUpper(strings.TrimSpace(v)) {
			case "", "PIX", "DINHEIRO", "CARTAO", "CARTÃO", "DÉBITO", "CRÉDITO":
				continue
			}
			parts = append(parts, v)
		}
		if len(parts) == 0 {
			return "Despesa"
		}
		return strings.Join(parts, " - ")
	}
	return section + uh
}

// Bitz normally uses Brazilian grouping. Parse cents without floating point.
var cashAmountRE = regexp.MustCompile(`^([+-]?)(?:R\$|BRL)?([+-]?)([0-9]{1,3}(?:\.[0-9]{3})+|[0-9]+)(?:[,.]([0-9]{1,2}))?$`)

func parseBRL(value string) (int64, bool) {
	s := strings.ReplaceAll(strings.ToUpper(strings.Join(strings.Fields(value), "")), "−", "-")
	parens := strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")
	if parens {
		s = s[1 : len(s)-1]
	}
	m := cashAmountRE.FindStringSubmatch(s)
	if m == nil || len(m[1]+m[2]) > 1 || parens && m[1]+m[2] != "" {
		return 0, false
	}
	if strings.Contains(m[3], ".") && m[4] != "" && !strings.Contains(s, ",") {
		return 0, false
	}
	digits := strings.ReplaceAll(m[3], ".", "") + (m[4] + "00")[:2]
	cents, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, false
	}
	if parens || m[1]+m[2] == "-" {
		cents = -cents
	}
	return cents, true
}

// A summary row is never a movement. Warn if the detail doesn't reconcile.
func expenseWarning(report bitz.CashReport) string {
	var actual int64
	for _, m := range report.Moves {
		if m.Section != "Despesas" || len(m.Cells) < 3 {
			continue
		}
		v, _ := parseBRL(m.Cells[len(m.Cells)-1])
		if v < 0 {
			v = -v
		}
		actual += v
	}
	for _, row := range report.Rows {
		switch strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(row[0]), ":"))) {
		case "total despesas", "total de despesas", "despesas", "total das despesas":
			expected, ok := parseBRL(row[1])
			if expected < 0 {
				expected = -expected
			}
			if ok && expected != actual {
				return fmt.Sprintf("Despesas no resumo do Bitz: %s. Lançamentos identificados: %s. O saldo pode estar incompleto.", cash.Money(expected), cash.Money(actual))
			}
		}
	}
	return ""
}

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/cash"
)

var confcaixaRE = regexp.MustCompile(`confcaixa/(\d+)`)

// cashSheet handles /caixa: first time asks for the open cash link, then
// pulls the analytical report and renders the whole-cash sheet PDF.
func (a *App) cashSheet(ctx context.Context, link string) ([]byte, string, error) {
	runtime := a.hotel
	if runtime == nil {
		return nil, "", fmt.Errorf("motor do hotel ainda não iniciou")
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
		return nil, "💰 Me manda o link do caixa aberto (o endereço com /sistema/confcaixa/…) que eu guardo e gero a folha. Nas próximas é só /caixa.", nil
	}
	cfg, password, err := runtime.bitz.Credentials(ctx)
	if err != nil {
		return nil, "", err
	}
	report, err := bitz.NewBrowserRunner().CashReport(ctx, cfg, password, cashID)
	if err != nil {
		return nil, "", fmt.Errorf("não consegui puxar o caixa %d: %v. Se o caixa trocou, manda /caixa com o link novo", cashID, err)
	}
	day := cash.Day{Date: time.Now().Format("2006-01-02")}
	seen := map[string]bool{}
	for _, row := range report.Rows {
		label := strings.TrimSuffix(strings.TrimSpace(row[0]), ":")
		cents := parseBRL(row[1])
		key := strings.ToLower(label)
		if seen[key] {
			continue
		}
		seen[key] = true
		switch {
		case key == "saldo inicial":
			day.OpeningCents = cents
		case key == "dinheiro":
			day.Entries = append(day.Entries, cash.Movement{Kind: "entrada", Method: "DINHEIRO", Description: "Caixa inteiro", Cents: cents})
		case key == "total cartão":
			day.Entries = append(day.Entries, cash.Movement{Kind: "entrada", Method: "CARTAO", Description: "Caixa inteiro", Cents: cents})
		case key == "pix":
			day.Entries = append(day.Entries, cash.Movement{Kind: "entrada", Method: "PIX", Description: "Caixa inteiro", Cents: cents})
		case key == "total depósito" && cents > 0:
			day.Entries = append(day.Entries, cash.Movement{Kind: "entrada", Method: "PIX", Description: "Depósito", Cents: cents})
		case (key == "despesas" || key == "descontos" || key == "sangrias" || key == "compras" || key == "cortesias") && cents > 0:
			day.Exits = append(day.Exits, cash.Movement{Kind: "saida", Method: "DINHEIRO", Description: label, Cents: cents})
		}
	}
	pdf, err := cash.PDF(day, time.Local)
	if err != nil {
		return nil, "", err
	}
	caption := fmt.Sprintf("💰 Folha do caixa %s (aberto em %s) — caixa inteiro.", report.Code, report.Opened)
	return pdf, caption, nil
}

func parseBRL(value string) int64 {
	value = strings.NewReplacer("R$", "", "BRL", "", ".", "", ",", ".", " ", "").Replace(value)
	f, _ := strconv.ParseFloat(value, 64)
	return int64(f*100 + 0.5)
}

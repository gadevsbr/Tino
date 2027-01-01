package cash

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

func PDF(day Day, location *time.Location) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetCompression(false)
	p.SetMargins(12, 10, 12)
	writeDay(p, day, location)
	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RangePDF keeps the daily cash layout, one page per recorded day.
func RangePDF(days []Day, location *time.Location) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetCompression(false)
	p.SetMargins(12, 10, 12)
	if len(days) > 1 {
		writeRangeSummary(p, days)
	}
	for _, day := range days {
		writeDay(p, day, location)
	}
	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeRangeSummary(p *fpdf.Fpdf, days []Day) {
	p.AddPage()
	tr := p.UnicodeTranslatorFromDescriptor("")
	p.SetFont("Arial", "B", 14)
	p.CellFormat(186, 12, tr("RESUMO DO CAIXA - "+formatDate(days[0].Date)+" a "+formatDate(days[len(days)-1].Date)), "", 1, "L", false, 0, "")
	p.SetFont("Arial", "B", 8)
	for _, heading := range []string{"DATA", "DINHEIRO RECEBIDO", "SAÍDAS EM DINHEIRO", "FINAL EM DINHEIRO"} {
		p.CellFormat(46.5, 8, tr(heading), "1", 0, "C", false, 0, "")
	}
	p.Ln(-1)
	var exits, cashTotal, cardTotal, pixTotal int64
	p.SetFont("Arial", "", 8)
	for _, day := range days {
		exits += day.CashExitTotal()
		cashTotal += day.MethodTotal("DINHEIRO")
		cardTotal += day.MethodTotal("CARTAO")
		pixTotal += day.MethodTotal("PIX")
		for _, value := range []string{formatDate(day.Date), Money(day.MethodTotal("DINHEIRO")), Money(day.CashExitTotal()), Money(day.FinalCents())} {
			p.CellFormat(46.5, 7, tr(value), "1", 0, "C", false, 0, "")
		}
		p.Ln(-1)
	}
	p.SetFont("Arial", "B", 8)
	for _, value := range []string{"PERÍODO", Money(cashTotal), Money(exits), Money(days[len(days)-1].FinalCents())} {
		p.CellFormat(46.5, 8, tr(value), "1", 0, "C", false, 0, "")
	}
	p.Ln(12)
	p.CellFormat(186, 7, tr("Abertura em dinheiro: "+Money(days[0].OpeningCents)+" | Fechamento em dinheiro: "+Money(days[len(days)-1].FinalCents())), "", 1, "L", false, 0, "")
	p.CellFormat(186, 7, tr(fmt.Sprintf("Entradas por método: Dinheiro %s | Cartão %s | PIX %s", Money(cashTotal), Money(cardTotal), Money(pixTotal))), "", 1, "L", false, 0, "")
}

func writeDay(p *fpdf.Fpdf, day Day, location *time.Location) {
	p.AddPage()
	tr := p.UnicodeTranslatorFromDescriptor("")
	p.SetFont("Arial", "B", 11)
	p.SetTextColor(220, 0, 0)
	title := "CAIXA - " + formatDate(day.Date)
	if day.ClosedAt != "" {
		title += " - FECHADO"
	}
	p.CellFormat(186, 6, tr(title), "", 1, "L", false, 0, "")
	p.SetTextColor(30, 80, 150)
	p.SetFont("Arial", "", 9)
	p.CellFormat(186, 5, tr("CAIXA INICIAL: "+Money(day.OpeningCents)+" (EM DINHEIRO)"), "", 1, "L", false, 0, "")
	p.Ln(2)
	p.SetTextColor(30, 130, 40)
	p.SetFont("Arial", "B", 9)
	p.CellFormat(186, 6, "ENTRADAS", "", 1, "C", false, 0, "")
	columns := []string{"DINHEIRO", "CARTÃO", "PIX"}
	widths := []float64{62, 62, 62}
	p.SetTextColor(0, 0, 0)
	p.SetFont("Arial", "B", 8)
	for i, h := range columns {
		p.CellFormat(widths[i], 7, tr(h), "1", 0, "C", false, 0, "")
	}
	p.Ln(-1)
	byMethod := map[string][]Movement{}
	for _, m := range day.Entries {
		byMethod[m.Method] = append(byMethod[m.Method], m)
	}
	rows := 1
	for _, method := range columns {
		key := method
		if key == "CARTÃO" {
			key = "CARTAO"
		}
		if len(byMethod[key]) > rows {
			rows = len(byMethod[key])
		}
	}
	if rows < 10 {
		rows = 10
	}
	p.SetFont("Arial", "", 7)
	for row := 0; row < rows; row++ {
		for i, method := range columns {
			key := method
			if key == "CARTÃO" {
				key = "CARTAO"
			}
			text := ""
			if row < len(byMethod[key]) {
				m := byMethod[key][row]
				text = movementText(m)
			}
			p.CellFormat(widths[i], 7, tr(text), "1", 0, "L", false, 0, "")
		}
		p.Ln(-1)
	}
	p.SetFont("Arial", "B", 7)
	p.CellFormat(186, 6, tr(fmt.Sprintf("DINHEIRO: %s   |   CARTÃO: %s   |   PIX: %s   |   TOTAL ENTRADAS: %s", Money(day.MethodTotal("DINHEIRO")), Money(day.MethodTotal("CARTAO")), Money(day.MethodTotal("PIX")), Money(day.EntryTotal()))), "1", 1, "C", false, 0, "")
	p.Ln(4)
	// Keep short expense lists with their totals. Repeat the date on every continuation.
	var lines []string
	p.SetFont("Arial", "", 8)
	for _, m := range day.Exits {
		if (m.Method == "PIX" || m.Method == "CARTAO") && !strings.HasPrefix(m.Description, "Estorno ") {
			m.Description = "[" + m.Method + "] " + m.Description
		}
		for _, line := range p.SplitLines([]byte(tr(movementText(m))), 186) {
			lines = append(lines, string(line))
		}
	}
	for len(lines) < 6 {
		lines = append(lines, "")
	}
	heading := func() {
		p.SetTextColor(220, 0, 0)
		p.SetFont("Arial", "B", 9)
		p.CellFormat(186, 6, tr("SAÍDAS - "+formatDate(day.Date)), "", 1, "C", false, 0, "")
		p.SetTextColor(0, 0, 0)
		p.SetFont("Arial", "", 8)
	}
	const bottom = 276
	if p.GetY()+13 > bottom || (len(lines) <= 32 && p.GetY()+6+7*float64(len(lines))+30 > bottom) {
		p.AddPage()
	}
	heading()
	for i, line := range lines {
		if p.GetY()+7 > bottom || (i == len(lines)-1 && p.GetY()+7+30 > bottom) {
			p.AddPage()
			heading()
		}
		p.CellFormat(186, 7, line, "1", 1, "L", false, 0, "")
	}
	p.SetTextColor(220, 0, 0)
	p.SetFont("Arial", "B", 9)
	p.CellFormat(186, 7, tr("CAIXA FINAL: "+Money(day.FinalCents())+" (EM DINHEIRO)"), "", 1, "L", false, 0, "")
	p.SetFont("Arial", "", 8)
	p.CellFormat(186, 5, tr("Total de saídas do dia: "+Money(day.ExitTotal())+"   |   Em dinheiro: "+Money(day.CashExitTotal())), "", 1, "L", false, 0, "")
	p.CellFormat(186, 5, tr("Em espécie: abertura "+Money(day.OpeningCents)+" + recebimentos "+Money(day.MethodTotal("DINHEIRO"))+" - retiradas "+Money(day.CashExitTotal())), "", 1, "L", false, 0, "")
	p.SetTextColor(0, 0, 0)
	p.SetFont("Arial", "B", 7)
	p.CellFormat(186, 6, tr(fmt.Sprintf("RECEBIDO NO DIA   |   DINHEIRO: %s   |   CARTÃO: %s   |   PIX: %s", Money(day.MethodTotal("DINHEIRO")), Money(day.MethodTotal("CARTAO")), Money(day.MethodTotal("PIX")))), "1", 1, "C", false, 0, "")
	p.SetTextColor(80, 80, 80)
	p.SetFont("Arial", "I", 7)
	p.CellFormat(186, 5, tr("Gerado em "+time.Now().In(location).Format("02/01/2006 às 15:04")), "", 1, "R", false, 0, "")
}

func formatDate(v string) string {
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return v
	}
	return t.Format("02/01/2006")
}
func movementText(m Movement) string { return fmt.Sprintf("%s - %s", Money(m.Cents), m.Description) }

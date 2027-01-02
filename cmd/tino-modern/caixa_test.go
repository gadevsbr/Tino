package main

import (
	"bytes"
	"context"
	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/cash"
	"github.com/gadevsbr/tino/internal/assistente/database"
	"path/filepath"
	"testing"
	"time"
)

func TestBitzCashDailyPDFAndDashboard(t *testing.T) {
	report := bitz.CashReport{Rows: [][2]string{{"Saldo inicial:", "R$ 100,00"}}, Moves: []bitz.CashMove{
		{Cells: []string{"01/01/27", "Dinheiro", "460,50"}},
		{Cells: []string{"31/12/2026 15:00", "PIX", "244.228,51"}},
		{Cells: []string{"01/01/2027", "Cartão", "2.109,60"}},
		{Cells: []string{"01/01/2027", "PIX", "8.461,51"}},
		{Section: "Despesas", Cells: []string{"31/12/26", "Compra", "-10,00"}},
		{Section: "Despesas", Cells: []string{"", "", "Outra", "-20,00"}},
	}}
	days, opening, pending, err := splitCashReport(report, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	if err != nil || len(days) != 2 || opening != 10000 || len(pending) != 1 || pending[0].Cents != 2000 || days[0].ExitTotal() != 1000 || days[0].NetCents()+opening != 24431851 {
		t.Fatalf("%+v %d %+v", days, opening, pending)
	}
	pdf, err := cash.PDF(days[1], time.UTC)
	if err != nil || !bytes.Contains(pdf, []byte("DINHEIRO: R$ 460,50")) || !bytes.Contains(pdf, []byte("CAIXA FINAL: R$ 550,50")) || bytes.Contains(pdf, []byte("244779,01")) {
		t.Fatalf("PDF incorreto: %v", err)
	}
	next, _, _, err := splitCashReport(report, time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC))
	if err != nil || len(next) != 3 || next[2].OpeningCents != 55050 || next[2].FinalCents() != 55050 || next[2].FinalMethodTotal("DINHEIRO") != 55050 {
		t.Fatal(next)
	}
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "cash.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := cash.NewRepository(db, time.UTC)
	date := days[1].Date
	if err := repo.OpenDate(ctx, date, 24431851, cash.BitzActor); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddDate(ctx, date, "EXIT", "", 2000, "Outra (sem data no Bitz)", cash.BitzActor, "old"); err != nil {
		t.Fatal(err)
	}
	if old, err := repo.ByDate(ctx, date); err != nil || old.FinalCents() != 24431851 || old.MethodTotal("DINHEIRO") != 0 {
		t.Fatal(old, err)
	}
	for range 2 {
		for _, day := range days {
			if saved, err := repo.ReplaceImportedDay(ctx, day, cash.BitzActor); err != nil || !saved {
				t.Fatal(saved, err)
			}
		}
	}
	stored, err := repo.Range(ctx, days[0].Date, date)
	if err != nil {
		t.Fatal(err)
	}
	f := financeSummary(days[0].Date, date, stored)
	if len(f.Daily) != 2 || f.BalanceCents != 55050 || f.CashCents != 46050 || f.Movements != 5 {
		t.Fatalf("%+v", f)
	}
	if row := f.Daily[1]; row.CashCents != 46050 || row.CardCents != 210960 || row.PixCents != 846151 || row.NetCents != 1103161 || row.ExitCents != 0 || row.OpeningCents != 9000 || row.FinalCents != 55050 {
		t.Fatalf("%+v", row)
	}
	if err := repo.OpenDate(ctx, date, 5000, "manual"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReplaceImportedDay(ctx, days[1], cash.BitzActor); err != nil {
		t.Fatal(err)
	}
	if day, err := repo.ByDate(ctx, date); err != nil || day.OpeningCents != 5000 {
		t.Fatal(day, err)
	}
}

func TestBitzZeroAndRefund(t *testing.T) {
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	report := bitz.CashReport{Rows: [][2]string{{"Saldo inicial", "100,00"}}, Moves: []bitz.CashMove{
		{Cells: []string{"20/12/2026", "PIX", "R$ 0,00"}},
		{Cells: []string{"20/12/2026", "PIX", "R$ 50,00"}},
		{Cells: []string{"20/12/2026", "PIX", "−R$ 15,20"}},
		{Section: "Despesas", Cells: []string{"20/12/2026", "Compra", "-4,80"}},
		{Section: "Despesas", Cells: []string{"20/12/2026", "Compra", "0"}},
	}}
	days, _, _, err := splitCashReport(report, now)
	if err != nil || len(days) != 1 {
		t.Fatal(days, err)
	}
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "cash.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := cash.NewRepository(db, time.UTC)
	for range 2 {
		if saved, err := repo.ReplaceImportedDay(ctx, days[0], cash.BitzActor); !saved || err != nil {
			t.Fatal(saved, err)
		}
	}
	day, err := repo.ByDate(ctx, "2026-12-20")
	if err != nil || len(day.Entries) != 1 || len(day.Exits) != 2 || day.Exits[0].Method != "PIX" || day.ExitTotal() != 2000 || day.FinalCents() != 9520 || day.MethodTotal("DINHEIRO") != 0 {
		t.Fatal(day, err)
	}
	report.Moves[2].Cells[2] = "indisponível"
	if days, _, _, err := splitCashReport(report, now); err == nil || len(days) > 0 {
		t.Fatal(days, err)
	}
	report.Moves = report.Moves[:1]
	if days, _, _, err := splitCashReport(report, now); err != nil || len(days) != 1 || days[0].FinalCents() != 10000 || len(days[0].Entries) != 0 {
		t.Fatal(days, err)
	}
}
func TestBitzAmounts(t *testing.T) {
	for s, want := range map[string]int64{"R$ 1.234,56": 123456, "BRL 10,5": 1050, "(R$ 5,10)": -510, "R$ -0,01": -1, "1.234": 123400, "12.55": 1255, "0": 0} {
		if got, ok := parseBRL(s); !ok || got != want {
			t.Errorf("%s: %d %v", s, got, ok)
		}
	}
	for _, s := range []string{"", "--", "1,2,3", "R$", "NaN", "1.234.55", "12,345", "999999999999999999999"} {
		if _, ok := parseBRL(s); ok {
			t.Error(s)
		}
	}
}

func TestCarryOnlyPhysicalCash(t *testing.T) {
	report := bitz.CashReport{Rows: [][2]string{{"Saldo inicial em dinheiro:", "100,00"}, {"Saldo inicial:", "244.318,51"}}, Moves: []bitz.CashMove{
		{Cells: []string{"01/01/27", "Dinheiro", "460,50"}},
		{Cells: []string{"01/01/27", "PIX", "8.461,51"}},
		{Cells: []string{"01/01/27", "Cartão", "2.109,60"}},
		{Section: "Despesas", Cells: []string{"01/01/27", "Cartão", "Compra", "35,00"}},
		{Section: "Despesas", Cells: []string{"01/01/27", "PIX", "Compra", "25,00"}},
		{Section: "Despesas", Cells: []string{"01/01/27", "Dinheiro", "Compra", "20,00"}},
		{Cells: []string{"02/01/27", "Cartão", "-50,00"}},
		{Cells: []string{"02/01/27", "Dinheiro", "-10,00"}},
	}}
	days, _, _, err := splitCashReport(report, time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC))
	if err != nil || len(days) != 2 {
		t.Fatal(days, err)
	}
	f := financeSummary(days[0].Date, days[1].Date, days)
	if f.OpeningCents != 10000 || f.Daily[0].CashExitCents != 8000 || f.Daily[0].FinalCents != 48050 || f.Daily[1].OpeningCents != 48050 || f.BalanceCents != 47050 || f.ExitCents != 14000 || f.EntryCents != 1103161 {
		t.Fatalf("%+v", f)
	}
}

func TestExpenseDetails(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "expenses.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := cash.NewRepository(db, time.UTC)
	report := bitz.CashReport{Rows: [][2]string{{"Saldo inicial:", "100,00"}, {"Total despesas", "55,00"}}, Moves: []bitz.CashMove{
		{Section: "Despesas", Cells: []string{"", "Frete", "15,00"}},
		{Section: "Despesas", Cells: []string{"", "Material", "PIX", "30,00"}},
		{Section: "Despesas", Cells: []string{"01/01/27", "Taxi", "Dinheiro", "10,00"}},
	}}
	if expenseWarning(report) != "" {
		t.Fatal(expenseWarning(report))
	}
	days, _, pending, err := splitCashReport(report, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	if err != nil || len(days) != 1 || len(pending) != 2 || days[0].FinalCents() != 9000 {
		t.Fatal(days, pending, err)
	}
	for range 2 {
		if err := repo.ReplaceUndated(ctx, 37, pending); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.ReplaceImportedDay(ctx, days[0], cash.BitzActor); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{ctx: ctx, hotel: &hotelRuntime{db: db, cash: repo, zone: time.UTC}}
	f, err := a.FinanceDashboard("2027-01-01", "2027-01-01")
	if err != nil || len(f.Undated) != 2 || f.UndatedCash != 4500 || f.UndatedTotal != 4500 || len(f.Expenses) != 1 || f.Expenses[0].Description != "Taxi" || f.BalanceCents != 9000 {
		t.Fatal(f, err)
	}
	pdf, err := cash.ExpensesPDF(37, append(f.Expenses, f.Undated...), f.BalanceCents)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Taxi", "Frete", "Material", "Sem data", "DINHEIRO", "45,00", "55,00"} {
		if !bytes.Contains(pdf, []byte(want)) {
			t.Fatal(want)
		}
	}
	report.Moves = report.Moves[:1]
	if expenseWarning(report) == "" {
		t.Fatal("missing warning")
	}
	if err := repo.ReplaceUndated(ctx, 37, nil); err != nil {
		t.Fatal(err)
	}
	if items, err := repo.Undated(ctx); err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}

func TestClosingPostsExpensesOnLastSheetOnlyOnce(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "close.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := cash.NewRepository(db, time.UTC)
	report := bitz.CashReport{Rows: [][2]string{{"Saldo inicial", "100,00"}}, Moves: []bitz.CashMove{
		{Cells: []string{"31/12/26", "Dinheiro", "50,00"}},
		{Section: "Despesas", Cells: []string{"31/12/26", "Taxi", "10,00"}},
		{Section: "Despesas", Cells: []string{"", "Frete", "15,00"}},
		{Section: "Despesas", Cells: []string{"", "Material", "PIX", "30,00"}},
	}}
	run := func(day int) []cash.Day {
		t.Helper()
		days, opening, pending, err := splitCashReport(report, time.Date(2027, 1, day, 12, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		saved, err := repo.ImportClosing(ctx, 37, days, opening, pending)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	run(1)
	days := run(1)
	names, pdfs, caption, err := cashSheets(days, time.UTC, "37")
	if err != nil || len(names) != 2 || names[1] != "01-01-2027.pdf" || len(pdfs) != 2 || !bytes.Contains([]byte(caption), []byte("95,00")) {
		t.Fatal(names, caption, err)
	}
	for _, s := range []string{"CAIXA - 01/01/2027", "15,00 - Frete", "30,00 - Material", "CAIXA FINAL: R$ 95,00"} {
		if !bytes.Contains(pdfs[1], []byte(s)) || bytes.Contains(pdfs[0], []byte(s)) {
			t.Fatal(s)
		}
	}
	a := &App{ctx: ctx, hotel: &hotelRuntime{db: db, cash: repo, zone: time.UTC}}
	f, err := a.FinanceDashboard("2027-01-01", "2027-01-01")
	if err != nil || len(f.Undated) != 0 || len(f.Expenses) != 2 || f.BalanceCents != 9500 || f.ExitCents != 4500 {
		t.Fatal(f, err)
	}
	report.Moves = append(report.Moves, report.Moves[2])
	next := run(2)
	if len(next) != 3 || len(next[1].Exits) != 2 || next[2].OpeningCents != 9500 || next[2].FinalCents() != 8000 {
		t.Fatal(next)
	}
	report.Closed = "02/01/2027 15:30"
	if len(run(3)) != 3 {
		t.Fatal("fechamento deslocado")
	}
}

func TestCashOmitsDeletedReceiptsAndPreservesReposts(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	report := bitz.CashReport{Rows: [][2]string{{"Saldo inicial", "100,00"}, {"Despesas", "15,00"}}, Moves: []bitz.CashMove{
		{ReceiptID: "123", Section: "Restaurante", Cells: []string{"01/01/27", "Dinheiro", "695,20"}},
		{ReceiptID: "124", Section: "Restaurante", Cells: []string{"01/01/27", "Dinheiro", "695,20"}},
		{ReceiptID: "123", Section: "Exclusões do caixa", Cells: []string{"02/01/27", "Dinheiro", "-695,20"}},
		{Section: "Despesas", Cells: []string{"", "Despesa excluída", "400,00"}},
		{Section: "Despesas", Cells: []string{"", "Mercado", "15,00"}},
		{Section: "Despesas", Excluded: true, Cells: []string{"", "Compra", "25,00"}},
		{Section: "Restaurante", Cells: []string{"02/01/27", "PIX", "REMOVIDO", "inválido"}},
		{Section: "Reservas", Cells: []string{"02/01/27", "Cartão", "Cancelado", "500,00"}},
		{Section: "Reservas", Cells: []string{"02/01/27", "Cartão", "Taxa de cancelamento", "30,00"}},
	}}
	days, opening, undated, e := splitCashReport(report, now)
	if e != nil || len(days) != 2 || len(undated) != 1 || expenseWarning(report) != "" {
		t.Fatal(days, undated, e, expenseWarning(report))
	}
	ctx := context.Background()
	db, e := database.Open(ctx, filepath.Join(t.TempDir(), "check.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	repo := cash.NewRepository(db, time.UTC)
	for range 2 {
		stored, e := repo.ImportClosing(ctx, 142, days, opening, undated)
		if e != nil || len(stored) != 2 {
			t.Fatal(stored, e)
		}
		if len(stored[0].Entries) != 1 || stored[0].FinalCents() != 79520 || stored[1].OpeningCents != 79520 || stored[1].FinalCents() != 78020 || len(stored[1].Entries) != 1 || stored[1].EntryTotal() != 3000 || stored[1].ExitTotal() != 1500 {
			t.Fatal(stored)
		}
		_, pdfs, _, e := cashSheets(stored, time.UTC, "142")
		if e != nil || len(pdfs) != 2 || bytes.Contains(pdfs[1], []byte("695,20")) || bytes.Contains(pdfs[1], []byte("500,00")) {
			t.Fatal(e)
		}
	}
	report.Moves[1].Excluded = true
	days, opening, undated, e = splitCashReport(report, now)
	if e != nil {
		t.Fatal(e)
	}
	stored, e := repo.ImportClosing(ctx, 142, days, opening, undated)
	if e != nil || len(stored[0].Entries) != 0 || stored[1].FinalCents() != 8500 {
		t.Fatal(stored, e)
	}
}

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
	days, opening, pending := splitCashReport(report, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	if len(days) != 2 || opening != 10000 || len(pending) != 1 || pending[0].Cents != 2000 || days[0].ExitTotal() != 1000 || days[0].NetCents()+opening != 24431851 {
		t.Fatalf("%+v %d %+v", days, opening, pending)
	}
	pdf, err := cash.PDF(days[1], time.UTC)
	if err != nil || !bytes.Contains(pdf, []byte("DINHEIRO: R$ 460,50")) || !bytes.Contains(pdf, []byte("CAIXA FINAL: R$ 255350,12")) || bytes.Contains(pdf, []byte("244779,01")) {
		t.Fatalf("PDF incorreto: %v", err)
	}
	next, _, _ := splitCashReport(report, time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC))
	if len(next) != 3 || next[2].OpeningCents != 25535012 || next[2].FinalCents() != 25535012 || next[2].FinalMethodTotal("DINHEIRO") != 0 {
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
	if old, err := repo.ByDate(ctx, date); err != nil || old.FinalCents() != 24431851 || old.FinalMethodTotal("DINHEIRO") != 0 {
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
	if len(f.Daily) != 2 || f.BalanceCents != 25535012 || f.CashCents != 46050 || f.Movements != 5 {
		t.Fatalf("%+v", f)
	}
	if row := f.Daily[1]; row.CashCents != 46050 || row.CardCents != 210960 || row.PixCents != 846151 || row.NetCents != 1103161 || row.ExitCents != 0 || row.OpeningCents != 24431851 || row.FinalCents != 25535012 {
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

package cash

import (
	"bytes"
	"context"
	"fmt"
	"github.com/go-pdf/fpdf"
)

type Expense struct {
	Date, Description, Method string
	CashID                    int
	Cents                     int64
}

func NewExpense(date string, id int, m Movement) Expense {
	method := m.Method
	if method == "" {
		method = "DINHEIRO"
	}
	return Expense{Date: date, CashID: id, Description: m.Description, Method: method, Cents: m.Cents}
}

// Replace the snapshot for this register only. No accounting date is inferred.
func (r *Repository) ReplaceUndated(ctx context.Context, id int, items []Movement) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM bitz_undated_expenses WHERE cash_id=?`, id); err != nil {
		return err
	}
	for i, m := range items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO bitz_undated_expenses(cash_id,position,description,method,amount_cents) VALUES(?,?,?,?,?)`, id, i, m.Description, m.Method, m.Cents); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) Undated(ctx context.Context) ([]Expense, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT cash_id,description,method,amount_cents FROM bitz_undated_expenses WHERE business_date='' ORDER BY cash_id DESC,position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Expense
	for rows.Next() {
		var x Expense
		if err := rows.Scan(&x.CashID, &x.Description, &x.Method, &x.Cents); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rows.Err()
}

func ExpensesPDF(id int, items []Expense, closing int64) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetCompression(false)
	p.SetMargins(12, 12, 12)
	tr := p.UnicodeTranslatorFromDescriptor("")
	p.SetHeaderFunc(func() {
		p.SetFont("Arial", "B", 14)
		p.SetTextColor(12, 95, 90)
		p.CellFormat(186, 11, tr(fmt.Sprintf("Despesas e estornos  |  Caixa Bitz %d", id)), "", 1, "L", false, 0, "")
		p.SetTextColor(25, 35, 45)
	})
	p.AddPage()
	var total, unknown, draw int64
	for _, x := range items {
		total += x.Cents
		if x.Date == "" {
			unknown += x.Cents
			if x.Method == "DINHEIRO" {
				draw += x.Cents
			}
		}
	}
	p.SetFont("Arial", "B", 10)
	p.MultiCell(186, 6, tr(fmt.Sprintf("Total das saídas: %s    |    Sem data: %s", Money(total), Money(unknown))), "", "L", false)
	p.SetFont("Arial", "", 9)
	p.MultiCell(186, 6, tr(fmt.Sprintf("Dinheiro nas folhas: %s  -  despesas em dinheiro sem data: %s  =  %s", Money(closing), Money(draw), Money(closing-draw))), "", "L", false)
	p.Ln(4)
	for _, x := range items {
		date := "Sem data"
		if x.Date != "" {
			date = formatDate(x.Date)
		}
		method := x.Method
		if method == "CARTAO" {
			method = "CARTÃO"
		}
		if p.GetY() > 260 {
			p.AddPage()
		}
		p.SetFillColor(232, 243, 241)
		p.SetFont("Arial", "B", 9)
		p.CellFormat(186, 7, tr(fmt.Sprintf(" %s    |    %s    |    %s", date, method, Money(x.Cents))), "", 1, "L", true, 0, "")
		p.SetFont("Arial", "", 9)
		p.MultiCell(186, 6, tr(x.Description), "", "L", false)
		p.Ln(2)
	}
	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

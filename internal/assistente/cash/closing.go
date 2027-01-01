package cash

import (
	"context"
	"fmt"
	"sort"
)

// ImportClosing saves the statement and its expense dates in one transaction.
// Bitz can omit both the date and the ID. Match identical lines by occurrence,
// so two purchases of the same amount remain two purchases on every refresh.
func (r *Repository) ImportClosing(ctx context.Context, id int, days []Day, opening int64, items []Movement) ([]Day, error) {
	if len(days) == 0 {
		return nil, fmt.Errorf("fechamento sem data")
	}
	last := days[len(days)-1].Date
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT description,method,amount_cents,business_date FROM bitz_undated_expenses WHERE cash_id=? AND business_date<>'' ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type key struct {
		description, method string
		cents               int64
	}
	prior := map[key][]string{}
	byDate := map[string]Day{}
	for _, day := range days {
		byDate[day.Date] = day
	}
	for rows.Next() {
		var k key
		var date string
		if err := rows.Scan(&k.description, &k.method, &k.cents, &date); err != nil {
			return nil, err
		}
		if date > last {
			return nil, fmt.Errorf("já existe lançamento posterior ao fechamento de %s", last)
		}
		prior[k] = append(prior[k], date)
		if _, ok := byDate[date]; !ok {
			byDate[date] = Day{Date: date, Bitz: true}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM bitz_undated_expenses WHERE cash_id=?`, id); err != nil {
		return nil, err
	}
	newlyAssigned := false
	for i, m := range items {
		k := key{m.Description, m.Method, m.Cents}
		date := last
		if dates := prior[k]; len(dates) > 0 {
			date = dates[0]
			prior[k] = dates[1:]
		} else {
			newlyAssigned = true
		}
		d := byDate[date]
		d.Exits = append(d.Exits, m)
		byDate[date] = d
		if _, err := tx.ExecContext(ctx, `INSERT INTO bitz_undated_expenses(cash_id,position,description,method,amount_cents,business_date) VALUES(?,?,?,?,?,?)`, id, i, m.Description, m.Method, m.Cents, date); err != nil {
			return nil, err
		}
	}
	dates := make([]string, 0, len(byDate))
	for date := range byDate {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	out := make([]Day, 0, len(dates))
	for _, date := range dates {
		d := byDate[date]
		d.OpeningCents = opening
		saved, err := replaceDay(ctx, tx, d, BitzActor)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", date, err)
		}
		if !saved && date == last && newlyAssigned {
			return nil, fmt.Errorf("caixa de %s já fechado. Reabra o dia para incluir as novas despesas", date)
		}
		// Read back the same rows as the dashboard, including manual entries.
		stored, err := readDay(ctx, tx, date)
		if err != nil {
			return nil, err
		}
		opening = stored.FinalCents()
		out = append(out, stored)
	}
	return out, tx.Commit()
}

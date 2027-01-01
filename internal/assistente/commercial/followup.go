package commercial

import (
	"context"
	"time"
)

const followupSchema = `CREATE TABLE IF NOT EXISTS quote_followups(
 account TEXT NOT NULL,contact TEXT NOT NULL,trigger_id TEXT NOT NULL,
 quoted INTEGER NOT NULL,chat TEXT NOT NULL DEFAULT '',sent INTEGER NOT NULL DEFAULT 0,
 stage INTEGER NOT NULL DEFAULT 0,last_attempt INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(account,contact));
 CREATE INDEX IF NOT EXISTS quote_followups_due ON quote_followups(account,sent);`

var followups = [...]struct {
	after time.Duration
	text  string
}{
	{time.Hour, "Oi! Conseguiu ver o orçamento da hospedagem? Se alguma opção te interessou, pode me mandar o número da categoria. Se preferir encerrar, digite *sair*."},
	{6 * time.Hour, "Ainda está planejando a viagem? Se precisar mudar as datas ou a quantidade de hóspedes, escreva o que mudou para ajustarmos o orçamento."},
	{20 * time.Hour, "Passando pela última vez sobre o orçamento. Se quiser continuar, é só responder por aqui. Os valores e a disponibilidade podem mudar."},
}

// A candidate is armed only after WhatsApp accepts the full quote and prompt.
func (s *Service) QuoteDelivered(ctx context.Context, account, contact, id, chat string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE quote_followups SET chat=?,sent=? WHERE account=? AND contact=? AND trigger_id=? AND sent=0`, chat, now.Unix(), account, contact, id)
	return err
}

func (s *Service) CancelFollowup(ctx context.Context, account, contact string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM quote_followups WHERE account=? AND contact=?`, account, contact)
	return err
}

type reminder struct {
	contact, id, chat  string
	quoted, sent, last int64
	stage              int
}

func (r reminder) next(now time.Time) int {
	if now.Hour() < 9 || now.Hour() >= 20 || now.Unix()-r.last < 3*3600 || r.sent == 0 {
		return 0
	}
	for i := len(followups); i > r.stage; i-- {
		if now.Sub(time.Unix(r.sent, 0)) >= followups[i-1].after {
			return i
		}
	}
	return 0
}

func (s *Service) eligible(ctx context.Context, account string, r reminder, now time.Time) (bool, error) {
	cfg, err := s.Configuration(ctx, account)
	if err != nil || cfg.Mode != Public {
		return false, err
	}
	st, err := s.load(ctx, account, r.contact)
	if err != nil || st.ConfigEpoch != cfg.Epoch || st.Paused || st.AwaitingProof || st.SelectedCategory != nil || len(st.SelectedRooms) > 0 || len(st.Categories) == 0 || st.QuotedAt.UnixNano() != r.quoted || !st.LastSeen.Equal(st.QuotedAt) || now.Sub(st.QuotedAt) >= 24*time.Hour {
		return false, err
	}
	if st.Plan != nil && st.Plan.CheckIn != "" {
		date, e := time.ParseInLocation("02/01/2006", st.Plan.CheckIn, now.Location())
		if e != nil || !now.Before(date.AddDate(0, 0, 1)) {
			return false, nil
		}
	}
	owner, changed, err := s.Owner(ctx, account, r.contact)
	return owner == "" && changed < r.quoted, err
}

// Release the DB cursor before checking state or sending. Reserve each attempt
// atomically so two schedulers or an ambiguous network timeout cannot resend it.
func (s *Service) RunFollowups(ctx context.Context, account string, now time.Time, send func(contact, chat, text string, current func() bool) error) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM quote_followups WHERE account=? AND quoted<=?`, account, now.Add(-24*time.Hour).UnixNano()); err != nil {
		return err
	}
	if now.Hour() < 9 || now.Hour() >= 20 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT contact,trigger_id,chat,quoted,sent,stage,last_attempt FROM quote_followups WHERE account=? AND sent>0 AND sent<=? AND stage<3`, account, now.Add(-time.Hour).Unix())
	if err != nil {
		return err
	}
	var due []reminder
	for rows.Next() {
		var r reminder
		if err := rows.Scan(&r.contact, &r.id, &r.chat, &r.quoted, &r.sent, &r.stage, &r.last); err != nil {
			rows.Close()
			return err
		}
		if r.next(now) > 0 {
			due = append(due, r)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, r := range due {
		ok, err := s.eligible(ctx, account, r, now)
		if err != nil {
			return err
		}
		if !ok {
			if _, err = s.db.ExecContext(ctx, `DELETE FROM quote_followups WHERE account=? AND contact=? AND trigger_id=?`, account, r.contact, r.id); err != nil {
				return err
			}
			continue
		}
		step := r.next(now)
		res, err := s.db.ExecContext(ctx, `UPDATE quote_followups SET stage=?,last_attempt=? WHERE account=? AND contact=? AND trigger_id=? AND stage=?`, step, now.Unix(), account, r.contact, r.id, r.stage)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			continue
		}
		current := func() bool {
			ok, e := s.eligible(ctx, account, r, now)
			if e != nil || !ok {
				return false
			}
			var one int
			return s.db.QueryRowContext(ctx, `SELECT 1 FROM quote_followups WHERE account=? AND contact=? AND trigger_id=? AND stage=?`, account, r.contact, r.id, step).Scan(&one) == nil
		}
		if current() {
			if e := send(r.contact, r.chat, followups[step-1].text, current); e != nil {
				s.RecordFailure(ctx, "whatsapp", account, r.contact, e)
			}
		}
	}
	return nil
}

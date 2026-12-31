package commercial

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Ownership survives quote resets, inactivity, midnight and application restarts.
// Even a release gets a new revision to invalidate queued replies.
func (s *Service) SetOwner(ctx context.Context, account, contact, reason string) error {
	if err := validIdentity(account, contact); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO guest_ownership VALUES(?,?,?,?) ON CONFLICT(account,contact) DO UPDATE SET reason=excluded.reason, changed=MAX(changed+1,excluded.changed)`, account, contact, reason, time.Now().UnixNano())
	return err
}

func (s *Service) ProtectHistory(ctx context.Context, account, contact, reason string, at time.Time) error {
	if err := validIdentity(account, contact); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO guest_ownership VALUES(?,?,?,?) ON CONFLICT(account,contact) DO UPDATE SET reason=excluded.reason,changed=excluded.changed WHERE reason='' AND changed<excluded.changed`, account, contact, reason, at.UnixNano())
	return err
}

func (s *Service) Owner(ctx context.Context, account, contact string) (string, int64, error) {
	var reason string
	var changed int64
	err := s.db.QueryRowContext(ctx, `SELECT reason,changed FROM guest_ownership WHERE account=? AND contact=?`, account, contact).Scan(&reason, &changed)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return reason, changed, err
}

func (s *Service) GuestStatus(ctx context.Context, account, contact string) (string, error) {
	reason, _, err := s.Owner(ctx, account, contact)
	if err != nil || reason != "" {
		return reason, err
	}
	st, err := s.load(ctx, account, contact)
	if err != nil {
		return "", err
	}
	if st.Paused {
		return "waiting", nil
	}
	if st.QuoteActive || st.AwaitingChoice || st.Plan != nil || len(st.Categories) > 0 {
		return "ai", nil
	}
	return "", nil
}

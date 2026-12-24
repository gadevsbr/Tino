package rooms

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrNotFound = errors.New("room not found")
var ErrNotCleaning = errors.New("room is not awaiting cleaning maintenance")
var ErrCleaningCompletedToday = errors.New("cleaning maintenance already completed today")
var ErrInvalidCheckout = errors.New("checkout must be after check-in")

type Repository struct {
	db       *sql.DB
	location *time.Location
}

const checkinOperatorKey = "rooms:checkin_operator"

func NewRepository(db *sql.DB, locations ...*time.Location) *Repository {
	location := time.Local
	if len(locations) > 0 && locations[0] != nil {
		location = locations[0]
	}
	return &Repository{db: db, location: location}
}

func (r *Repository) Get(ctx context.Context, number int) (Room, error) {
	var room Room
	var status string
	var created, updated string
	err := r.db.QueryRowContext(ctx, `SELECT id,number,floor,operational_status,observation,bitz_category,guest_count,created_at,updated_at FROM rooms WHERE number=?`, number).Scan(&room.ID, &room.Number, &room.Floor, &status, &room.Observation, &room.BitzCategory, &room.GuestCount, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Room{}, ErrNotFound
	}
	if err != nil {
		return Room{}, err
	}
	room.Status = Status(status)
	room.CreatedAt, _ = parseTime(created)
	room.UpdatedAt, _ = parseTime(updated)
	return room, nil
}

func (r *Repository) UpdateStatus(ctx context.Context, number int, status Status, actor, source, messageID string) (bool, Status, error) {
	return r.UpdateStatusWithGuests(ctx, number, status, 0, actor, source, messageID)
}

func (r *Repository) UpdateStatusWithGuests(ctx context.Context, number int, status Status, guests int, actor, source, messageID string) (bool, Status, error) {
	if !status.Valid() {
		return false, "", fmt.Errorf("invalid status %q", status)
	}
	if guests < 0 || ((status == Entry || status == OccupiedClean) && guests < 1) {
		return false, "", fmt.Errorf("guest count required for %s", status)
	}
	if status != Entry && status != OccupiedClean {
		guests = 0
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()
	var id int64
	var old Status
	var completedDate string
	if err := tx.QueryRowContext(ctx, `SELECT id,operational_status,cleaning_completed_date FROM rooms WHERE number=?`, number).Scan(&id, &old, &completedDate); errors.Is(err, sql.ErrNoRows) {
		return false, "", ErrNotFound
	} else if err != nil {
		return false, "", err
	}
	if status == OccupiedClean && completedDate == time.Now().In(r.location).Format("2006-01-02") {
		return false, old, ErrCleaningCompletedToday
	}
	var oldGuests int
	if err := tx.QueryRowContext(ctx, `SELECT guest_count FROM rooms WHERE id=?`, id).Scan(&oldGuests); err != nil {
		return false, "", err
	}
	if old == status && oldGuests == guests {
		if status == OccupiedClean && completedDate != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE rooms SET cleaning_completed_date='',cleaning_completed_by='',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, id); err != nil {
				return false, "", err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, id, old, status, actor, source, messageID); err != nil {
				return false, "", err
			}
			return true, old, tx.Commit()
		}
		if status != Entry && status != OccupiedClean {
			if _, err := tx.ExecContext(ctx, `DELETE FROM room_stays WHERE room_id=?`, id); err != nil {
				return false, "", err
			}
		}
		return false, old, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rooms SET operational_status=?,guest_count=?,cleaning_completed_date='',cleaning_completed_by='',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, status, guests, id); err != nil {
		return false, "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, id, old, status, actor, source, messageID); err != nil {
		return false, "", err
	}
	if status != Entry && status != OccupiedClean {
		if _, err := tx.ExecContext(ctx, `DELETE FROM room_stays WHERE room_id=?`, id); err != nil {
			return false, "", err
		}
	}
	return true, old, tx.Commit()
}

func (r *Repository) ScheduleEntry(ctx context.Context, number, guests int, checkout, actor, source, messageID string, now time.Time) (bool, Status, error) {
	checkIn := now.In(r.location).Format("2006-01-02")
	checkOutDate, dateErr := time.ParseInLocation("2006-01-02", checkout, r.location)
	checkOut := checkOutDate.Format("2006-01-02")
	if dateErr != nil || guests < 1 || checkOut <= checkIn {
		return false, "", ErrInvalidCheckout
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()
	var id int64
	var old Status
	var oldGuests int
	if err = tx.QueryRowContext(ctx, `SELECT id,operational_status,guest_count FROM rooms WHERE number=?`, number).Scan(&id, &old, &oldGuests); errors.Is(err, sql.ErrNoRows) {
		return false, "", ErrNotFound
	} else if err != nil {
		return false, "", err
	}
	changed := old != Entry || oldGuests != guests
	if changed {
		if _, err = tx.ExecContext(ctx, `UPDATE rooms SET operational_status=?,guest_count=?,cleaning_completed_date='',cleaning_completed_by='',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, Entry, guests, id); err != nil {
			return false, "", err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, id, old, Entry, actor, source, messageID); err != nil {
			return false, "", err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO room_stays(room_id,check_in,check_out,guest_count,created_by,created_at,updated_at) VALUES (?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'),strftime('%Y-%m-%dT%H:%M:%fZ','now')) ON CONFLICT(room_id) DO UPDATE SET check_in=excluded.check_in,check_out=excluded.check_out,guest_count=excluded.guest_count,created_by=excluded.created_by,checkin_confirmed_at='',confirmation_sent_date='',updated_at=excluded.updated_at`, id, checkIn, checkOut, guests, actor)
	if err != nil {
		return false, "", err
	}
	return changed, old, tx.Commit()
}

func (r *Repository) ApplyScheduledStatuses(ctx context.Context, now time.Time) (int, error) {
	local := now.In(r.location)
	today := local.Format("2006-01-02")
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	type stay struct {
		roomID, number, guests, currentGuests   int
		checkIn, checkOut, completed, confirmed string
		status                                  Status
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.room_id,r.number,s.guest_count,r.guest_count,s.check_in,s.check_out,r.cleaning_completed_date,s.checkin_confirmed_at,r.operational_status FROM room_stays s JOIN rooms r ON r.id=s.room_id ORDER BY r.number`)
	if err != nil {
		return 0, err
	}
	var stays []stay
	for rows.Next() {
		var item stay
		if err = rows.Scan(&item.roomID, &item.number, &item.guests, &item.currentGuests, &item.checkIn, &item.checkOut, &item.completed, &item.confirmed, &item.status); err != nil {
			rows.Close()
			return 0, err
		}
		stays = append(stays, item)
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	changed := 0
	for _, item := range stays {
		if item.confirmed == "" {
			continue
		}
		checkoutDue := today > item.checkOut || today == item.checkOut && local.Hour() >= 12
		if checkoutDue {
			if item.status != CheckoutToday {
				if _, err = tx.ExecContext(ctx, `UPDATE rooms SET operational_status=?,guest_count=0,cleaning_completed_date='',cleaning_completed_by='',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, CheckoutToday, item.roomID); err != nil {
					return 0, err
				}
				if _, err = tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, item.roomID, item.status, CheckoutToday, "Tino", "AUTOMATIC_STAY", fmt.Sprintf("stay-checkout-%d-%s", item.number, item.checkOut)); err != nil {
					return 0, err
				}
				changed++
			}
			if _, err = tx.ExecContext(ctx, `DELETE FROM room_stays WHERE room_id=?`, item.roomID); err != nil {
				return 0, err
			}
			continue
		}
		if today > item.checkIn {
			needsUpdate := item.status != OccupiedClean || item.currentGuests != item.guests || item.completed != "" && item.completed != today
			if needsUpdate {
				completed := item.completed
				if completed != today {
					completed = ""
				}
				if _, err = tx.ExecContext(ctx, `UPDATE rooms SET operational_status=?,guest_count=?,cleaning_completed_date=?,cleaning_completed_by=CASE WHEN ?='' THEN '' ELSE cleaning_completed_by END,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, OccupiedClean, item.guests, completed, completed, item.roomID); err != nil {
					return 0, err
				}
				if item.status != OccupiedClean {
					if _, err = tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, item.roomID, item.status, OccupiedClean, "Tino", "AUTOMATIC_STAY", fmt.Sprintf("stay-cleaning-%d-%s", item.number, today)); err != nil {
						return 0, err
					}
				}
				changed++
			}
		}
	}
	return changed, tx.Commit()
}

func (r *Repository) SetCheckinOperator(ctx context.Context, phone string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO settings(key,value,updated_at) VALUES(?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now')) ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`, checkinOperatorKey, phone)
	return err
}

func (r *Repository) CheckinOperator(ctx context.Context) (string, error) {
	var phone string
	err := r.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, checkinOperatorKey).Scan(&phone)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return phone, err
}

func (r *Repository) PendingCheckinReminder(ctx context.Context, now time.Time) (string, []int, error) {
	phone, err := r.CheckinOperator(ctx)
	if err != nil || phone == "" || now.In(r.location).Hour() < 15 {
		return phone, nil, err
	}
	today := now.In(r.location).Format("2006-01-02")
	rows, err := r.db.QueryContext(ctx, `SELECT r.number FROM room_stays s JOIN rooms r ON r.id=s.room_id WHERE s.check_in<=? AND s.checkin_confirmed_at='' AND s.confirmation_sent_date<>? ORDER BY r.number`, today, today)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	var numbers []int
	for rows.Next() {
		var number int
		if err = rows.Scan(&number); err != nil {
			return "", nil, err
		}
		numbers = append(numbers, number)
	}
	return phone, numbers, rows.Err()
}

func (r *Repository) MarkCheckinReminderSent(ctx context.Context, numbers []int, now time.Time) error {
	date := now.In(r.location).Format("2006-01-02")
	for _, number := range numbers {
		if _, err := r.db.ExecContext(ctx, `UPDATE room_stays SET confirmation_sent_date=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE room_id=(SELECT id FROM rooms WHERE number=?) AND checkin_confirmed_at=''`, date, number); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) ConfirmCheckin(ctx context.Context, number int, confirmed bool, now time.Time) error {
	value := ""
	if confirmed {
		value = now.UTC().Format(time.RFC3339Nano)
	}
	result, err := r.db.ExecContext(ctx, `UPDATE room_stays SET checkin_confirmed_at=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE room_id=(SELECT id FROM rooms WHERE number=?)`, value, number)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) CompleteCleaning(ctx context.Context, number int, actor, messageID string, now time.Time) error {
	today := now.In(r.location).Format("2006-01-02")
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	var status Status
	var completed string
	err = tx.QueryRowContext(ctx, `SELECT id,operational_status,cleaning_completed_date FROM rooms WHERE number=?`, number).Scan(&id, &status, &completed)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != OccupiedClean {
		return ErrNotCleaning
	}
	if completed == today {
		return ErrCleaningCompletedToday
	}
	if _, err = tx.ExecContext(ctx, `UPDATE rooms SET cleaning_completed_date=?,cleaning_completed_by=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, today, actor, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO audit_log(event,actor,details,created_at) VALUES ('CLEANING_COMPLETED',?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, actor, fmt.Sprintf("room=%d message_id=%s", number, messageID)); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repository) CleaningCompletedToday(ctx context.Context, number int, now time.Time) (bool, error) {
	var date string
	err := r.db.QueryRowContext(ctx, `SELECT cleaning_completed_date FROM rooms WHERE number=?`, number).Scan(&date)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return date == now.In(r.location).Format("2006-01-02"), err
}

func (r *Repository) Count(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM rooms`).Scan(&n)
	return n, err
}

func (r *Repository) ListAll(ctx context.Context) ([]Room, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,number,floor,operational_status,observation,bitz_category,guest_count,created_at,updated_at FROM rooms ORDER BY number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Room
	for rows.Next() {
		var room Room
		var status, created, updated string
		if err := rows.Scan(&room.ID, &room.Number, &room.Floor, &status, &room.Observation, &room.BitzCategory, &room.GuestCount, &created, &updated); err != nil {
			return nil, err
		}
		room.Status = Status(status)
		room.CreatedAt, _ = parseTime(created)
		room.UpdatedAt, _ = parseTime(updated)
		result = append(result, room)
	}
	return result, rows.Err()
}

func (r *Repository) ListByStatus(ctx context.Context, status Status) ([]Room, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,number,floor,operational_status,observation,bitz_category,guest_count,created_at,updated_at FROM rooms WHERE operational_status=? ORDER BY number`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Room
	for rows.Next() {
		var room Room
		var raw, created, updated string
		if err := rows.Scan(&room.ID, &room.Number, &room.Floor, &raw, &room.Observation, &room.BitzCategory, &room.GuestCount, &created, &updated); err != nil {
			return nil, err
		}
		room.Status = Status(raw)
		room.CreatedAt, _ = parseTime(created)
		room.UpdatedAt, _ = parseTime(updated)
		result = append(result, room)
	}
	return result, rows.Err()
}

func (r *Repository) Counts(ctx context.Context) (map[Status]int, error) {
	result := map[Status]int{}
	rows, err := r.db.QueryContext(ctx, `SELECT operational_status,COUNT(*) FROM rooms GROUP BY operational_status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var status Status
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		result[status] = count
	}
	return result, rows.Err()
}

func (r *Repository) GuestTotals(ctx context.Context) (map[Status]int, error) {
	result := map[Status]int{}
	rows, err := r.db.QueryContext(ctx, `SELECT operational_status,COALESCE(SUM(guest_count),0) FROM rooms WHERE operational_status IN (?,?) GROUP BY operational_status`, Entry, OccupiedClean)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var status Status
		var total int
		if err := rows.Scan(&status, &total); err != nil {
			return nil, err
		}
		result[status] = total
	}
	return result, rows.Err()
}

func (r *Repository) SetObservation(ctx context.Context, number int, text string) error {
	result, err := r.db.ExecContext(ctx, `UPDATE rooms SET observation=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE number=?`, text, number)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) SetBitzCategory(ctx context.Context, number int, category string) error {
	category = strings.TrimSpace(category)
	if !ValidBitzCategory(category) {
		return fmt.Errorf("invalid Bitz category %q", category)
	}
	result, err := r.db.ExecContext(ctx, `UPDATE rooms SET bitz_category=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE number=?`, category, number)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// BitzAllocationCandidates returns all configured rooms and the subset that
// may be allocated. Bitz still decides date availability; INTERDITADO is an
// additional local operational block.
func (r *Repository) BitzAllocationCandidates(ctx context.Context, category string) (configured, eligible []int, err error) {
	if !ValidBitzCategory(category) || strings.TrimSpace(category) == "" {
		return nil, nil, fmt.Errorf("invalid Bitz category %q", category)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT number,operational_status FROM rooms WHERE bitz_category=? ORDER BY number`, category)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var number int
		var status Status
		if err := rows.Scan(&number, &status); err != nil {
			return nil, nil, err
		}
		configured = append(configured, number)
		if status != Maintenance {
			eligible = append(eligible, number)
		}
	}
	return configured, eligible, rows.Err()
}

type HistoryEntry struct {
	Old       Status
	New       Status
	CreatedAt time.Time
}

type StatusChange struct {
	Number     int
	Old, New   Status
	GuestCount int
}

func (r *Repository) ChangesByMessage(ctx context.Context, messageID string) ([]StatusChange, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT r.number,h.old_status,h.new_status,r.guest_count FROM room_history h JOIN rooms r ON r.id=h.room_id WHERE h.message_id=? ORDER BY r.number`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []StatusChange
	for rows.Next() {
		var change StatusChange
		if err := rows.Scan(&change.Number, &change.Old, &change.New, &change.GuestCount); err != nil {
			return nil, err
		}
		result = append(result, change)
	}
	return result, rows.Err()
}

func (r *Repository) History(ctx context.Context, number, limit int) ([]HistoryEntry, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT h.old_status,h.new_status,h.created_at FROM room_history h JOIN rooms r ON r.id=h.room_id WHERE r.number=? ORDER BY h.created_at DESC LIMIT ?`, number, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		var raw string
		if err := rows.Scan(&h.Old, &h.New, &raw); err != nil {
			return nil, err
		}
		h.CreatedAt, _ = parseTime(raw)
		result = append(result, h)
	}
	return result, rows.Err()
}

func (r *Repository) BatchUpdate(ctx context.Context, numbers []int, status Status, actor, source, messageID string) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	changed := 0
	for _, number := range numbers {
		var id int64
		var old Status
		var completedDate string
		if err := tx.QueryRowContext(ctx, `SELECT id,operational_status,cleaning_completed_date FROM rooms WHERE number=?`, number).Scan(&id, &old, &completedDate); errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("%w: %d", ErrNotFound, number)
		} else if err != nil {
			return 0, err
		}
		if status == OccupiedClean && completedDate == time.Now().In(r.location).Format("2006-01-02") {
			return 0, fmt.Errorf("%w: %d", ErrCleaningCompletedToday, number)
		}
		if status != Entry && status != OccupiedClean {
			if _, err := tx.ExecContext(ctx, `DELETE FROM room_stays WHERE room_id=?`, id); err != nil {
				return 0, err
			}
		}
		if old == status {
			if status == OccupiedClean && completedDate != "" {
				if _, err := tx.ExecContext(ctx, `UPDATE rooms SET cleaning_completed_date='',cleaning_completed_by='',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, id); err != nil {
					return 0, err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, id, old, status, actor, source, messageID); err != nil {
					return 0, err
				}
				changed++
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE rooms SET operational_status=?,cleaning_completed_date='',cleaning_completed_by='',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, status, id); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, id, old, status, actor, source, messageID); err != nil {
			return 0, err
		}
		changed++
	}
	return changed, tx.Commit()
}

func parseTime(v string) (t time.Time, err error) { return time.Parse("2006-01-02T15:04:05.000Z", v) }

// ApplyPanelStatus mirrors a status read from the Bitz UH panel. The panel is
// the source of truth, so guest-count and cleaning rules for manual commands
// do not apply; guest_count is preserved.
func (r *Repository) ApplyPanelStatus(ctx context.Context, number int, status Status) (bool, error) {
	if !status.Valid() {
		return false, fmt.Errorf("invalid status %q", status)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var id int64
	var old Status
	if err := tx.QueryRowContext(ctx, `SELECT id,operational_status FROM rooms WHERE number=?`, number).Scan(&id, &old); errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	} else if err != nil {
		return false, err
	}
	if old == status {
		return false, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rooms SET operational_status=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, status, id); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO room_history(room_id,old_status,new_status,changed_by,source,message_id,created_at) VALUES (?,?,?,?,?,?,strftime('%Y-%m-%dT%H:%M:%fZ','now'))`, id, old, status, "bitz", "painel-uh", ""); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

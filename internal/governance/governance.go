// Package governance is the housekeeping queue: housekeepers with individual
// PINs pick rooms from a general queue derived from the Bitz UH panel
// (grey-dirty awaiting housekeeping + rooms in Limpeza). Marking a room done
// records who cleaned it and when; writing the release back to Bitz is the
// next slice.
package governance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
)

type Housekeeper struct {
	Name    string `json:"name"`
	PinHash string `json:"pinHash"`
}

func PinHash(name, pin string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(name)) + ":" + strings.TrimSpace(pin)))
	return hex.EncodeToString(sum[:])
}

type Task struct {
	Room     int       `json:"room"`
	Date     string    `json:"date"`
	State    string    `json:"state"` // pending|assumed|done
	By       string    `json:"by,omitempty"`
	Started  time.Time `json:"started,omitempty"`
	Finished time.Time `json:"finished,omitempty"`
	Release  string    `json:"release,omitempty"` // released|failed: ...
}

type QueueItem struct {
	Room     int    `json:"room"`
	Category string `json:"category"`
	Kind     string `json:"kind"` // cinza-sujo|limpeza
	Period   string `json:"period,omitempty"`
	State    string `json:"state"`
	By       string `json:"by,omitempty"`
	Release  string `json:"release,omitempty"`
}

type fileShape struct {
	Housekeepers []Housekeeper `json:"housekeepers"`
	Tasks        []Task        `json:"tasks"`
	GroupJID     string        `json:"groupJid,omitempty"`
	GroupName    string        `json:"groupName,omitempty"`
}

// Group returns the housekeepers WhatsApp group chosen for clean notices.
func (s *Store) Group() (jid, name string) {
	file := s.load()
	return file.GroupJID, file.GroupName
}

func (s *Store) SetGroup(jid, name string) error {
	file := s.load()
	file.GroupJID = strings.TrimSpace(jid)
	file.GroupName = strings.TrimSpace(name)
	return s.save(file)
}

type Store struct{ path string }

func NewStore(dir string) *Store { return &Store{path: filepath.Join(dir, "governance.json")} }

func (s *Store) load() fileShape {
	var file fileShape
	if raw, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(raw, &file)
	}
	return file
}

func (s *Store) save(file fileShape) error {
	raw, err := json.Marshal(file)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) Housekeepers() []Housekeeper { return s.load().Housekeepers }

func (s *Store) AddHousekeeper(name, pin string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(strings.TrimSpace(pin)) < 4 {
		return errors.New("nome e PIN de pelo menos 4 dígitos são obrigatórios")
	}
	file := s.load()
	for i, item := range file.Housekeepers {
		if strings.EqualFold(item.Name, name) {
			file.Housekeepers[i].PinHash = PinHash(name, pin)
			return s.save(file)
		}
	}
	file.Housekeepers = append(file.Housekeepers, Housekeeper{Name: name, PinHash: PinHash(name, pin)})
	return s.save(file)
}

func (s *Store) RemoveHousekeeper(name string) error {
	file := s.load()
	kept := file.Housekeepers[:0]
	for _, item := range file.Housekeepers {
		if !strings.EqualFold(item.Name, name) {
			kept = append(kept, item)
		}
	}
	file.Housekeepers = kept
	return s.save(file)
}

// Queue derives today's housekeeping queue from the panel snapshot, merged
// with task state. Check-ins first, then Limpeza, then grey-dirty.
func (s *Store) Queue(snapshot bitz.PanelSnapshot, today string) []QueueItem {
	tasks := map[int]Task{}
	for _, task := range s.load().Tasks {
		if task.Date == today {
			tasks[task.Room] = task
		}
	}
	var items []QueueItem
	for _, room := range snapshot.Rooms {
		kind := ""
		switch {
		case room.CheckoutToday && room.CheckinToday && (room.Status == "checkin" || room.Status == "ocupado"):
			kind = "saida-entrada"
		case room.Status == "checkin":
			kind = "checkin"
		case room.Status == "limpeza":
			kind = "limpeza"
		case room.DirtyBlock():
			kind = "cinza-sujo"
		default:
			continue
		}
		item := QueueItem{Room: room.Number, Category: room.Category, Kind: kind, Period: room.Period, State: "pending"}
		if task, ok := tasks[room.Number]; ok {
			item.State, item.By, item.Release = task.State, task.By, task.Release
		}
		items = append(items, item)
	}
	priority := map[string]int{"saida-entrada": 0, "checkin": 1, "limpeza": 2, "cinza-sujo": 3}
	sort.Slice(items, func(i, j int) bool {
		if priority[items[i].Kind] != priority[items[j].Kind] {
			return priority[items[i].Kind] < priority[items[j].Kind]
		}
		return items[i].Room < items[j].Room
	})
	return items
}

func (s *Store) act(room int, by, today string, done bool, now time.Time) error {
	by = strings.TrimSpace(by)
	if by == "" {
		return errors.New("camareira não identificada")
	}
	file := s.load()
	for i, task := range file.Tasks {
		if task.Room == room && task.Date == today {
			if task.State == "done" {
				return fmt.Errorf("UH %d já foi concluída hoje por %s", room, task.By)
			}
			if done {
				file.Tasks[i].State, file.Tasks[i].Finished = "done", now
				if file.Tasks[i].By == "" {
					file.Tasks[i].By = by
				}
			} else {
				if task.State == "assumed" && !strings.EqualFold(task.By, by) {
					return fmt.Errorf("UH %d já assumida por %s", room, task.By)
				}
				file.Tasks[i].State, file.Tasks[i].By, file.Tasks[i].Started = "assumed", by, now
			}
			return s.save(file)
		}
	}
	task := Task{Room: room, Date: today, By: by, Started: now, State: "assumed"}
	if done {
		task.State, task.Finished = "done", now
	}
	file.Tasks = append(file.Tasks, task)
	// Keep 60 days of history.
	cutoff := now.AddDate(0, 0, -60).Format("2006-01-02")
	kept := file.Tasks[:0]
	for _, item := range file.Tasks {
		if item.Date >= cutoff {
			kept = append(kept, item)
		}
	}
	file.Tasks = kept
	return s.save(file)
}

func (s *Store) Assume(room int, by, today string, now time.Time) error {
	return s.act(room, by, today, false, now)
}

func (s *Store) Done(room int, by, today string, now time.Time) error {
	return s.act(room, by, today, true, now)
}

func (s *Store) Tasks(today string) []Task {
	var out []Task
	for _, task := range s.load().Tasks {
		if task.Date == today {
			out = append(out, task)
		}
	}
	return out
}

// ClearHistory erases every recorded task (assumed/done) so the queue can be
// tested from zero. Housekeepers are kept.
func (s *Store) ClearHistory() error {
	file := s.load()
	file.Tasks = nil
	return s.save(file)
}

// SetRelease records the Bitz write outcome for a finished room.
func (s *Store) SetRelease(room int, date, release string) error {
	file := s.load()
	for i := range file.Tasks {
		if file.Tasks[i].Room == room && file.Tasks[i].Date == date {
			file.Tasks[i].Release = release
		}
	}
	return s.save(file)
}

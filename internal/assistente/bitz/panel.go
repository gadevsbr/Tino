package bitz

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// PanelRoom is one UH card read from the Bitz UH panel (read-only).
type PanelRoom struct {
	Number        int    `json:"number"`
	Category      string `json:"category"`
	Status        string `json:"status"` // disponivel|interditado|limpeza|ocupado|checkin|desconhecido
	Dirty         bool   `json:"dirty"`
	Justification string `json:"justification,omitempty"`
	Period        string `json:"period,omitempty"`
	Title         string `json:"title,omitempty"`
	Text          string `json:"text,omitempty"`
	Background    string `json:"bg,omitempty"`
	CheckinToday  bool   `json:"checkin,omitempty"`
	CheckoutToday bool   `json:"checkout,omitempty"`
}

// DirtyBlock reports whether a grey room is blocked as dirty awaiting
// housekeeping (justification mentions sujo), as opposed to maintenance.
func (r PanelRoom) DirtyBlock() bool {
	return r.Status == "interditado" && strings.Contains(normalizeText(r.Justification), "sujo")
}

type PanelSnapshot struct {
	ReadAt   time.Time      `json:"readAt"`
	Rooms    []PanelRoom    `json:"rooms"`
	Counters map[string]int `json:"counters"`
}

func (s PanelSnapshot) GreyDirty() []PanelRoom {
	var out []PanelRoom
	for _, room := range s.Rooms {
		if room.DirtyBlock() {
			out = append(out, room)
		}
	}
	return out
}

func (r *ScraplingRunner) ReadPanel(ctx context.Context, cfg Config, password string) (PanelSnapshot, error) {
	result, err := r.run(ctx, "rooms", cfg, password, ReservationRequest{})
	if err != nil {
		return PanelSnapshot{}, err
	}
	snapshot := result.Panel
	snapshot.ReadAt = time.Now()
	sort.Slice(snapshot.Rooms, func(i, j int) bool { return snapshot.Rooms[i].Number < snapshot.Rooms[j].Number })
	for i := range snapshot.Rooms {
		snapshot.Rooms[i].Justification, snapshot.Rooms[i].Period = parsePanelTitle(snapshot.Rooms[i].Title)
		snapshot.Rooms[i].Title = ""
	}
	if len(snapshot.Rooms) < 40 {
		return PanelSnapshot{}, errors.New("Bitz: leitura do painel UH incompleta")
	}
	return snapshot, nil
}

var (
	justificationRe = regexp.MustCompile(`(?i)(?:justificativa|observa[cç][aã]o|manuten[cç][aã]o):\s*(.+)$`)
	periodRe        = regexp.MustCompile(`(?i)per[ií]odo:\s*(.+)$`)
)

func parsePanelTitle(title string) (string, string) {
	justification, period := "", ""
	if m := justificationRe.FindStringSubmatch(title); m != nil {
		justification = strings.TrimSpace(m[1])
	}
	if m := periodRe.FindStringSubmatch(title); m != nil {
		period = strings.TrimSpace(m[1])
	}
	return justification, period
}

func normalizeText(value string) string {
	replacer := strings.NewReplacer("á", "a", "à", "a", "ã", "a", "é", "e", "í", "i", "ó", "o", "õ", "o", "ú", "u", "ç", "c")
	return replacer.Replace(strings.ToLower(value))
}

// PanelStore persists the latest panel reading and the daily 16h photograph
// (who was grey-dirty awaiting housekeeping; never auto-released same day).
type PanelStore struct{ path string }

type panelFile struct {
	Latest PanelSnapshot            `json:"latest"`
	Photo  map[string]PanelSnapshot `json:"photo16h,omitempty"`
}

func NewPanelStore(dir string) *PanelStore {
	return &PanelStore{path: filepath.Join(dir, "bitz-panel.json")}
}

func (s *PanelStore) load() panelFile {
	var file panelFile
	raw, err := os.ReadFile(s.path)
	if err == nil {
		_ = json.Unmarshal(raw, &file)
	}
	if file.Photo == nil {
		file.Photo = map[string]PanelSnapshot{}
	}
	return file
}

func (s *PanelStore) Save(snapshot PanelSnapshot, photoDate string) error {
	file := s.load()
	file.Latest = snapshot
	if photoDate != "" {
		if _, exists := file.Photo[photoDate]; !exists {
			file.Photo[photoDate] = snapshot
		}
	}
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

func (s *PanelStore) Latest() (PanelSnapshot, bool) {
	file := s.load()
	return file.Latest, len(file.Latest.Rooms) > 0
}

func (s *PanelStore) Photo(date string) (PanelSnapshot, bool) {
	snapshot, ok := s.load().Photo[date]
	return snapshot, ok
}

// ReleaseRoom frees a room in Bitz after housekeeping marked it clean:
// Disponibilizar for grey-dirty, mass clean for the dirty flag. Returns the
// fresh panel snapshot read after the write.
func (r *ScraplingRunner) ReleaseRoom(ctx context.Context, cfg Config, password string, room int) (PanelSnapshot, error) {
	result, err := r.runRoom(ctx, "release_room", cfg, password, ReservationRequest{}, room)
	if err != nil {
		return PanelSnapshot{}, err
	}
	snapshot := result.Panel
	snapshot.ReadAt = time.Now()
	sort.Slice(snapshot.Rooms, func(i, j int) bool { return snapshot.Rooms[i].Number < snapshot.Rooms[j].Number })
	for i := range snapshot.Rooms {
		snapshot.Rooms[i].Justification, snapshot.Rooms[i].Period = parsePanelTitle(snapshot.Rooms[i].Title)
		snapshot.Rooms[i].Title = ""
	}
	return snapshot, nil
}

// CashReport reads the analytical cash report for a confcaixa id.
func (r *ScraplingRunner) CashReport(ctx context.Context, cfg Config, password string, cashID int) (CashReport, error) {
	result, err := r.runRoom(ctx, "cash_report", cfg, password, ReservationRequest{}, cashID)
	return result.Cash, err
}

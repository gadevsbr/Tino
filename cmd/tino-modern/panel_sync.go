package main

import (
	"strings"
	"fmt"
	"context"
	"errors"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/rooms"
	"github.com/gadevsbr/tino/internal/governance"
)

// panelStatus maps a Bitz panel room onto the local room map (which feeds
// the rooms report PDF). The panel is the source of truth; unknown statuses
// leave the room untouched. Grey-dirty and the SUJO flag mean "to clean",
// maintenance grey stays interdicted.
func panelStatus(room bitz.PanelRoom) (rooms.Status, bool) {
	switch room.Status {
	case "disponivel":
		if room.Dirty {
			return rooms.Dirty, true
		}
		return rooms.AvailableClean, true
	case "interditado":
		if room.DirtyBlock() {
			return rooms.Dirty, true
		}
		return rooms.Maintenance, true
	case "limpeza":
		return rooms.Dirty, true
	case "ocupado":
		if room.CheckoutToday && room.CheckinToday {
			return rooms.CheckoutEntry, true
		}
		if room.CheckoutToday {
			return rooms.CheckoutToday, true
		}
		return rooms.OccupiedClean, true
	case "checkin":
		if room.CheckoutToday {
			return rooms.CheckoutEntry, true
		}
		return rooms.Entry, true
	}
	return "", false
}

// syncPanelRooms reads the Bitz UH panel (read-only), persists the snapshot
// (plus the daily 16h photograph) and mirrors statuses into the room map.
func (a *App) syncPanelRooms(ctx context.Context) (bitz.PanelSnapshot, error) {
	runtime := a.hotel
	if runtime == nil {
		return bitz.PanelSnapshot{}, errors.New("motor do hotel ainda não iniciou")
	}
	cfg, password, err := runtime.bitz.Credentials(ctx)
	if err != nil {
		return bitz.PanelSnapshot{}, err
	}
	snapshot, err := bitz.NewBrowserRunner().ReadPanel(ctx, cfg, password)
	if err != nil {
		return bitz.PanelSnapshot{}, err
	}
	photoDate := ""
	now := time.Now().In(runtime.zone)
	if now.Hour() >= 16 {
		photoDate = now.Format("2006-01-02")
	}
	store := bitz.NewPanelStore(runtime.dataDir)
	if err := store.Save(snapshot, photoDate); err != nil {
		return snapshot, err
	}
	for _, room := range snapshot.Rooms {
		status, ok := panelStatus(room)
		if !ok {
			continue
		}
		_, _ = runtime.rooms.ApplyPanelStatus(ctx, room.Number, status)
	}
	return snapshot, nil
}

// panelSyncLoop mirrors the Bitz panel every 30 minutes during operating
// hours when the Bitz integration is enabled. Failures are silent here; the
// manual button surfaces errors in the UI.
func (a *App) panelSyncLoop() {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-timer.C:
		}
		if runtime := a.hotel; runtime != nil {
			if cfg, err := runtime.bitz.Load(a.ctx); err == nil && cfg.Enabled {
				hour := time.Now().In(runtime.zone).Hour()
				if hour >= 6 && hour < 23 {
					_, _ = a.syncPanelRooms(a.ctx)
				}
			}
		}
		timer.Reset(30 * time.Minute)
	}
}

type PanelSnapshotDTO struct {
	ReadAt    string           `json:"readAt"`
	Counters  map[string]int   `json:"counters"`
	Rooms     []bitz.PanelRoom `json:"rooms"`
	GreyDirty []int            `json:"greyDirty"`
	Photo16h  bool             `json:"photo16h"`
}

func panelDTO(snapshot bitz.PanelSnapshot, photo bool) PanelSnapshotDTO {
	dto := PanelSnapshotDTO{Counters: snapshot.Counters, Rooms: snapshot.Rooms, Photo16h: photo}
	if !snapshot.ReadAt.IsZero() {
		dto.ReadAt = snapshot.ReadAt.Format("02/01 15:04")
	}
	for _, room := range snapshot.GreyDirty() {
		dto.GreyDirty = append(dto.GreyDirty, room.Number)
	}
	return dto
}

func (a *App) GetPanelSnapshot() PanelSnapshotDTO {
	if a.hotel == nil {
		return PanelSnapshotDTO{}
	}
	store := bitz.NewPanelStore(a.hotel.dataDir)
	snapshot, _ := store.Latest()
	_, photo := store.Photo(time.Now().In(a.hotel.zone).Format("2006-01-02"))
	return panelDTO(snapshot, photo)
}

func (a *App) SyncPanelNow() (PanelSnapshotDTO, error) {
	_, err := a.syncPanelRooms(a.ctx)
	if err != nil {
		return PanelSnapshotDTO{}, err
	}
	return a.GetPanelSnapshot(), nil
}

type GovernanceDTO struct {
	Housekeepers []string               `json:"housekeepers"`
	Queue        []governance.QueueItem `json:"queue"`
}

func (a *App) GetGovernance() GovernanceDTO {
	if a.hotel == nil {
		return GovernanceDTO{}
	}
	store := governance.NewStore(a.hotel.dataDir)
	dto := GovernanceDTO{}
	for _, item := range store.Housekeepers() {
		dto.Housekeepers = append(dto.Housekeepers, item.Name)
	}
	if snapshot, ok := bitz.NewPanelStore(a.hotel.dataDir).Latest(); ok {
		dto.Queue = store.Queue(snapshot, time.Now().In(a.hotel.zone).Format("2006-01-02"))
	}
	return dto
}

func (a *App) AddHousekeeper(name, pin string) error {
	if a.hotel == nil {
		return errors.New("motor do hotel ainda não iniciou")
	}
	return governance.NewStore(a.hotel.dataDir).AddHousekeeper(name, pin)
}

func (a *App) RemoveHousekeeper(name string) error {
	if a.hotel == nil {
		return errors.New("motor do hotel ainda não iniciou")
	}
	return governance.NewStore(a.hotel.dataDir).RemoveHousekeeper(name)
}

// releaseOrNotify is the primary path (release in Bitz) with the
// housekeepers group message as fallback when the automation fails.
func (a *App) releaseOrNotify(ctx context.Context, room int, by, consumption string) (string, error) {
	runtime := a.hotel
	if runtime == nil {
		return "", errors.New("motor do hotel ainda não iniciou")
	}
	cfg, password, err := runtime.bitz.Credentials(ctx)
	if err == nil {
		var snapshot bitz.PanelSnapshot
		snapshot, err = bitz.NewBrowserRunner().ReleaseRoom(ctx, cfg, password, room)
		if err == nil {
			_ = bitz.NewPanelStore(runtime.dataDir).Save(snapshot, "")
			for _, item := range snapshot.Rooms {
				if status, ok := panelStatus(item); ok {
					_, _ = runtime.rooms.ApplyPanelStatus(ctx, item.Number, status)
				}
			}
			if consumption != "" {
				_ = a.notifyCleanRoom(ctx, room, by, consumption, true)
			}
			return "released", nil
		}
	}
	if notifyErr := a.notifyCleanRoom(ctx, room, by, consumption, false); notifyErr != nil {
		return "", fmt.Errorf("Bitz: %v; grupo: %v", err, notifyErr)
	}
	return "notified", nil
}

// notifyCleanRoom tells the housekeepers WhatsApp group a room is clean,
// so reception releases it in Bitz. (Direct Bitz release was dropped
// 25/12/2026: the panel automation kept failing.)
func (a *App) notifyCleanRoom(ctx context.Context, room int, by, consumption string, released bool) error {
	runtime := a.hotel
	if runtime == nil || runtime.service == nil {
		return errors.New("motor do hotel ainda não iniciou")
	}
	jid, _ := governance.NewStore(runtime.dataDir).Group()
	if jid == "" {
		return errors.New("grupo das camareiras não escolhido no Tino (Integração Bitz > Camareiras)")
	}
	name := strings.TrimSpace(by)
	if name == "" {
		name = "camareira"
	}
	body := fmt.Sprintf("✅ Quarto %d limpo por %s. Pode liberar no Bitz.", room, name)
	if released {
		body = fmt.Sprintf("✅ Quarto %d limpo por %s e liberado no Bitz.", room, name)
	}
	if consumption != "" {
		body += "\n\n🍫 Consumação do frigobar:\n" + consumption
	}
	return runtime.service.SendGroupText(ctx, jid, body)
}

type HousekeeperGroupDTO struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

func (a *App) GetHousekeeperGroup() HousekeeperGroupDTO {
	if a.hotel == nil {
		return HousekeeperGroupDTO{}
	}
	jid, name := governance.NewStore(a.hotel.dataDir).Group()
	return HousekeeperGroupDTO{JID: jid, Name: name}
}

func (a *App) SetHousekeeperGroup(jid, name string) error {
	if a.hotel == nil {
		return errors.New("motor do hotel ainda não iniciou")
	}
	return governance.NewStore(a.hotel.dataDir).SetGroup(jid, name)
}

func (a *App) ListWhatsAppGroups() ([]HousekeeperGroupDTO, error) {
	if a.hotel == nil || a.hotel.service == nil {
		return nil, errors.New("motor do hotel ainda não iniciou")
	}
	groups, err := a.hotel.service.ListGroupsExported(context.Background())
	if err != nil {
		return nil, err
	}
	out := make([]HousekeeperGroupDTO, 0, len(groups))
	for _, g := range groups {
		out = append(out, HousekeeperGroupDTO{JID: g.JID, Name: g.Name})
	}
	return out, nil
}

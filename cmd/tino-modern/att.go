package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/governance"
)

// /att: compare the current Bitz scenario with the last one saved for this
// command only, report what changed (released rooms, new check-ins, etc.)
// and save the new scenario. Changes also go to the housekeepers group.
type attRoom struct {
	Status   string `json:"status"`
	Dirty    bool   `json:"dirty"`
	Checkin  bool   `json:"checkin"`
	Checkout bool   `json:"checkout"`
}

type attScenario struct {
	At    time.Time         `json:"at"`
	Rooms map[int]attRoom   `json:"rooms"`
}

func attLabel(room bitz.PanelRoom) string {
	if room.CheckoutToday && room.CheckinToday {
		return "saída e entrada hoje"
	}
	switch room.Status {
	case "disponivel":
		if room.Dirty {
			return "disponível sujo"
		}
		return "disponível"
	case "interditado":
		if room.DirtyBlock() {
			return "interditado sujo"
		}
		return "interditado"
	case "limpeza":
		return "limpeza"
	case "ocupado":
		if room.CheckoutToday {
			return "ocupado, sai hoje"
		}
		return "ocupado"
	case "checkin":
		return "entrada hoje"
	}
	return room.Status
}

func (a *App) scenarioDiff(ctx context.Context) (string, error) {
	runtime := a.hotel
	if runtime == nil {
		return "", fmt.Errorf("motor do hotel ainda não iniciou")
	}
	snapshot, err := a.syncPanelRooms(ctx)
	if err != nil {
		return "", fmt.Errorf("não consegui ler o Bitz agora: %v", err)
	}
	current := attScenario{At: time.Now(), Rooms: map[int]attRoom{}}
	labels := map[int]string{}
	for _, room := range snapshot.Rooms {
		current.Rooms[room.Number] = attRoom{Status: room.Status, Dirty: room.Dirty, Checkin: room.CheckinToday, Checkout: room.CheckoutToday}
		labels[room.Number] = attLabel(room)
	}
	path := filepath.Join(runtime.dataDir, "att-scenario.json")
	var previous attScenario
	raw, readErr := os.ReadFile(path)
	if readErr == nil {
		_ = json.Unmarshal(raw, &previous)
	}
	if data, err := json.Marshal(current); err == nil {
		tmp := path + ".tmp"
		if os.WriteFile(tmp, data, 0o600) == nil {
			_ = os.Rename(tmp, path)
		}
	}
	if len(previous.Rooms) == 0 {
		return "📸 Cenário salvo. Manda /att de novo depois que eu comparo e aviso o que mudou.", nil
	}
	var lines []string
	numbers := make([]int, 0, len(current.Rooms))
	for number := range current.Rooms {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	for _, number := range numbers {
		now, before := current.Rooms[number], previous.Rooms[number]
		if now == before {
			continue
		}
		switch {
		case now.Status == "disponivel" && before.Status != "disponivel":
			lines = append(lines, fmt.Sprintf("✅ Quarto %d liberou (agora: %s)", number, labels[number]))
		case now.Checkin && !before.Checkin:
			lines = append(lines, fmt.Sprintf("🛎️ Quarto %d: nova entrada hoje (agora: %s)", number, labels[number]))
		case now.Status == "checkin" && before.Status != "checkin":
			lines = append(lines, fmt.Sprintf("🛎️ Quarto %d virou entrada hoje", number))
		default:
			lines = append(lines, fmt.Sprintf("🔄 Quarto %d mudou: %s", number, labels[number]))
		}
	}
	since := previous.At.Format("15:04")
	if len(lines) == 0 {
		return fmt.Sprintf("Nada mudou desde as %s. ✅", since), nil
	}
	message := fmt.Sprintf("🔔 Mudanças desde as %s:\n%s", since, strings.Join(lines, "\n"))
	if jid, _ := governance.NewStore(runtime.dataDir).Group(); jid != "" && runtime.service != nil {
		_ = runtime.service.SendGroupText(ctx, jid, message)
	}
	return message, nil
}

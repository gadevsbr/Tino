package bitz

import "testing"

func TestParsePanelTitle(t *testing.T) {
	justification, _ := parsePanelTitle("Interditado Observação: SUJO Manutenção: aguardando camareira")
	if justification == "" {
		t.Fatal("justificativa vazia")
	}
	room := PanelRoom{Status: "interditado", Justification: justification}
	if !room.DirtyBlock() {
		t.Fatal("cinza SUJO deve ser bloqueio por sujeira")
	}
	maintenance := PanelRoom{Status: "interditado", Justification: "Observação: problema ar"}
	if maintenance.DirtyBlock() {
		t.Fatal("manutenção não é bloqueio por sujeira")
	}
}

func TestPanelStorePhotoOnce(t *testing.T) {
	store := NewPanelStore(t.TempDir())
	snapshot := PanelSnapshot{Rooms: []PanelRoom{{Number: 101, Status: "interditado", Justification: "SUJO"}}}
	if err := store.Save(snapshot, "2026-12-24"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(PanelSnapshot{Rooms: []PanelRoom{{Number: 102}}}, "2026-12-24"); err != nil {
		t.Fatal(err)
	}
	photo, ok := store.Photo("2026-12-24")
	if !ok || len(photo.Rooms) != 1 || photo.Rooms[0].Number != 101 {
		t.Fatalf("fotografia das 16h foi sobrescrita: %+v", photo)
	}
}

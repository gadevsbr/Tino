package governance

import (
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
)

func TestQueueAndFlow(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.AddHousekeeper("Maria", "1234"); err != nil {
		t.Fatal(err)
	}
	snapshot := bitz.PanelSnapshot{Rooms: []bitz.PanelRoom{
		{Number: 101, Status: "interditado", Justification: "SUJO"},
		{Number: 103, Status: "limpeza", Dirty: true},
		{Number: 111, Status: "interditado", Justification: "PROBLEMA NO AR"},
		{Number: 105, Status: "disponivel"},
		{Number: 106, Status: "checkin"},
	}}
	queue := store.Queue(snapshot, "2026-12-24")
	if len(queue) != 3 || queue[0].Room != 106 || queue[1].Room != 103 || queue[2].Room != 101 {
		t.Fatalf("fila errada: %+v", queue)
	}
	now := time.Now()
	if err := store.Assume(101, "Maria", "2026-12-24", now); err != nil {
		t.Fatal(err)
	}
	if err := store.Assume(101, "Joana", "2026-12-24", now); err == nil {
		t.Fatal("segunda camareira não pode assumir o mesmo quarto")
	}
	if err := store.Done(101, "Maria", "2026-12-24", now); err != nil {
		t.Fatal(err)
	}
	queue = store.Queue(snapshot, "2026-12-24")
	if queue[2].State != "done" || queue[2].By != "Maria" {
		t.Fatalf("estado final errado: %+v", queue[2])
	}
}

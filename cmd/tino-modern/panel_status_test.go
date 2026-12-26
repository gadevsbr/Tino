package main

import (
	"testing"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/rooms"
)

func TestPanelStatusSameDayTurnover(t *testing.T) {
	cases := []struct {
		room bitz.PanelRoom
		want rooms.Status
	}{
		{bitz.PanelRoom{Status: "ocupado", CheckoutToday: true, CheckinToday: true}, rooms.CheckoutEntry},
		{bitz.PanelRoom{Status: "ocupado", CheckoutToday: true}, rooms.CheckoutToday},
		{bitz.PanelRoom{Status: "ocupado"}, rooms.OccupiedClean},
		{bitz.PanelRoom{Status: "checkin", CheckoutToday: true}, rooms.CheckoutEntry},
		{bitz.PanelRoom{Status: "checkin"}, rooms.Entry},
	}
	for _, tc := range cases {
		got, ok := panelStatus(tc.room)
		if !ok || got != tc.want {
			t.Fatalf("%+v: got %q ok=%v, want %q", tc.room, got, ok, tc.want)
		}
	}
}

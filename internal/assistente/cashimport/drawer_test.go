package cashimport

import (
	"github.com/gadevsbr/tino/internal/assistente/cash"
	"testing"
	"time"
)

func TestDrawerPDF(t *testing.T) {
	day := cash.Day{Date: "2027-01-01", OpeningCents: 10000, Entries: []cash.Movement{{Method: "DINHEIRO", Cents: 46050, Description: "Restaurante"}, {Method: "PIX", Cents: 846151, Description: "Restaurante"}, {Method: "CARTAO", Cents: 210960, Description: "Restaurante"}}, Exits: []cash.Movement{{Method: "PIX", Cents: 1000, Description: "Estorno PIX - Restaurante"}, {Method: "DINHEIRO", Cents: 2000, Description: "Compra"}}}
	data, e := cash.PDF(day, time.UTC)
	if e != nil {
		t.Fatal(e)
	}
	doc, e := Parse("01-01-2027.pdf", data)
	if e != nil || doc.Review || doc.OpeningCents != 10000 || doc.FinalCents != 54050 || len(doc.Exits) != 2 || doc.Exits[0].Method != "PIX" || len(doc.Entries) != 3 {
		t.Fatalf("%+v %v", doc, e)
	}
}

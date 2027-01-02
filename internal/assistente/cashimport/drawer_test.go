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

func TestIgnoreVoidRowsOnly(t *testing.T) {
	for _, s := range []string{"R$ 100,00 - Pagamento excluído", "R$ 33,00 - Exclusão de dinheiro", "R$ 50,00 - Cancelado"} {
		if _, ok := movement(s); ok {
			t.Error(s)
		}
	}
	for _, s := range []string{"R$ 20,00 - Estorno PIX", "R$ 35,00 - Taxa de cancelamento"} {
		if _, ok := movement(s); !ok {
			t.Error(s)
		}
	}
}

func TestEqualPositionGlyphsPreserveReadingOrder(t *testing.T) {
	var items []piece
	for _, s := range []string{"R$120,00-Restaurante", "R$120,00-Excluído"} {
		for _, r := range s {
			items = append(items, piece{x: 34, y: 700, text: string(r)})
		}
	}
	if got := rowText(groupRows(items)[0]); got != "R$120,00-RestauranteR$120,00-Excluído" {
		t.Fatal(got)
	}
}

package whatsapp

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/gadevsbr/tino/internal/assistente/catalog"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/database"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func TestQuoteFollowupOnlyAfterDelivery(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "follow.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	controller, err := commercial.New(ctx, db, func(context.Context, string, string, string) (commercial.QuoteReply, error) {
		return commercial.QuoteReply{Text: "Orçamento", Messages: []string{"R$ 300"}, Categories: []omnibees.Category{{Name: "Apartamento", Key: "a"}}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = controller.Configure(ctx, "a", commercial.Config{Mode: commercial.Public}); err != nil {
		t.Fatal(err)
	}
	s := &Service{commercial: controller, domainDB: db, catalogRepo: catalog.NewRepository(db)}
	if err = s.catalogRepo.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		contact string
		fail    bool
	}{{"5573900000001", true}, {"5573900000002", false}} {
		s.sendOverride = func(_ context.Context, _ types.JID, m *waE2E.Message) (whatsmeow.SendResponse, error) {
			if tc.fail && m.GetConversation() == "R$ 300" {
				return whatsmeow.SendResponse{}, errors.New("offline")
			}
			return whatsmeow.SendResponse{}, nil
		}
		chat := types.NewJID(tc.contact, types.DefaultUserServer)
		s.handleGuestAs(context.WithValue(ctx, openingWaited{}, true), "a", tc.contact, tc.contact, "1", "oi", chat, false, false)
		s.handleGuestAs(context.WithValue(ctx, openingWaited{}, true), "a", tc.contact, tc.contact, "2", "orçamento", chat, false, false)
		var sent int64
		if err = db.QueryRow("SELECT sent FROM quote_followups WHERE contact=?", tc.contact).Scan(&sent); err != nil || tc.fail != (sent == 0) {
			t.Fatal(tc, sent, err)
		}
	}
}

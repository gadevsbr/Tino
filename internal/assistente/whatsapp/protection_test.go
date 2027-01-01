package whatsapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/config"
	"github.com/gadevsbr/tino/internal/assistente/database"
	"github.com/gadevsbr/tino/internal/chat"
	"github.com/gadevsbr/tino/internal/session"
	wa "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestProtectedActivationAndTakeover(t *testing.T) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	history, err := chat.Open(filepath.Join(dir, "history.db"))
	must(err)
	defer history.Close()
	mgr, err := session.Open(ctx, dir, "test", false)
	must(err)
	defer mgr.Close()
	owner := types.NewJID("5511000000000", types.DefaultUserServer)
	mgr.Client.Store.ID = &owner
	db, err := database.Open(ctx, filepath.Join(dir, "hotel.db"))
	must(err)
	defer db.Close()
	quote := func(context.Context, string, string, string) (commercial.QuoteReply, error) {
		return commercial.QuoteReply{}, nil
	}
	c, err := commercial.New(ctx, db, quote)
	must(err)
	p := &Protection{ID: "comercial", Store: history}
	s := &Service{guard: p, commercial: c, domainDB: db, client: mgr.Client, cfg: config.Config{Timezone: time.UTC}}
	must(s.ensureTransportSchema(ctx))
	c.BeforeActivation = s.Activate
	base := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	evt := func(number string, ts time.Time, out bool) *events.Message {
		j := types.NewJID(number, types.DefaultUserServer)
		return &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: j, Sender: j, IsFromMe: out}, ID: number, Timestamp: ts}, Message: &wa.Message{Conversation: proto.String("oi")}}
	}
	for _, tc := range []struct {
		n            string
		age          time.Duration
		out, pending bool
	}{
		{"5511111111111", time.Hour, false, false}, {"5511222222222", 12 * time.Hour, true, false}, {"5511333333333", 72 * time.Hour, false, true}, {"5511444444444", 48 * time.Hour, false, false},
	} {
		must(history.SaveEventAccount(ctx, p.ID, evt(tc.n, base.Add(-tc.age), tc.out), tc.pending))
	}
	must(history.SaveEventAccount(ctx, "operacao", evt("5511555555555", base, false), true))
	counts, err := s.Snapshot(ctx, base, false)
	must(err)
	if counts != (Counts{1, 1, 1}) {
		t.Fatal(counts)
	}
	account := s.accountJID()
	must(s.Activate(ctx, account, base))
	for _, n := range []string{"5511111111111", "5511222222222", "5511333333333"} {
		reason, _, err := c.Owner(ctx, account, n)
		must(err)
		if reason == "" {
			t.Fatal("unprotected", n)
		}
		other, _, err := c.Owner(ctx, "other", n)
		must(err)
		if other != "" {
			t.Fatal("cross-account lock")
		}
	}
	for _, n := range []string{"5511444444444", "5511555555555"} {
		reason, _, err := c.Owner(ctx, account, n)
		must(err)
		if reason != "" {
			t.Fatal("unexpected lock", n)
		}
	}
	must(c.Configure(ctx, account, commercial.Config{Mode: commercial.Public}))
	future := time.Now().Add(time.Minute)
	if _, ok := s.protectGuest(ctx, account, "offline", future); ok {
		t.Fatal("sync bypass")
	}
	s.syncProtection(&events.OfflineSyncCompleted{})
	if _, ok := s.protectGuest(ctx, account, "old", time.Now().Add(-time.Minute)); ok {
		t.Fatal("replay")
	}
	n := "5511666666666"
	queued, ok := s.protectGuest(ctx, account, n, future)
	if !ok || !allowedSend(queued) {
		t.Fatal("new contact blocked")
	}
	manual := evt(n, time.Now(), true)
	_, err = db.Exec("INSERT INTO whatsapp_transport_sent VALUES (?,?)", account, n)
	must(err)
	s.onEvent(manual)
	if !allowedSend(queued) {
		t.Fatal("own echo treated as human")
	}
	manual.Info.ID = "web"
	s.onEvent(manual)
	if allowedSend(queued) {
		t.Fatal("queued reply after manual takeover")
	}
	s.commercial, err = commercial.New(ctx, db, quote)
	must(err)
	if _, ok = s.protectGuest(ctx, account, n, future.Add(48*time.Hour)); ok {
		t.Fatal("lock lost on restart")
	}
	must(s.SetHuman(ctx, manual.Info.Chat, false))
	if allowedSend(queued) {
		t.Fatal("old reply resurrected after resume")
	}
	fresh, ok := s.protectGuest(ctx, account, n, future)
	if !ok {
		t.Fatal("new message blocked after release")
	}
	p.Importing.Add(1)
	if allowedSend(fresh) {
		t.Fatal("sending during import")
	}
	p.Importing.Add(-1)
	s.syncProtection(&events.Disconnected{})
	if allowedSend(fresh) {
		t.Fatal("sending during disconnection")
	}
}

func TestLinkedAccountIgnoresPeerReply(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "transport.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Service{domainDB: db}
	if err := s.ensureTransportSchema(ctx); err != nil {
		t.Fatal(err)
	}
	for _, account := range []string{"comercial", "operacao"} {
		id := "sent-" + account
		if _, err := db.Exec("INSERT INTO whatsapp_transport_sent VALUES(?,?)", account, id); err != nil {
			t.Fatal(err)
		}
		if !s.wasSent(ctx, id) || s.wasSent(ctx, "manual-"+account) {
			t.Fatal(account)
		}
		evt := &events.Message{}
		evt.Info.ID = id
		evt.Info.Chat = types.NewJID("5511999999999", types.DefaultUserServer)
		evt.Info.Sender = evt.Info.Chat
		evt.Message = &wa.Message{Conversation: proto.String("Data inválida. Envie o check-in em DD/MM/AAAA.")}
		s.onEvent(evt)
	}
}

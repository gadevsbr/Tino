package main

import (
	"context"
	"fmt"
	"github.com/gadevsbr/tino/internal/accounts"
	assistapp "github.com/gadevsbr/tino/internal/assistente/app"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/config"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"github.com/gadevsbr/tino/internal/assistente/database"
	"github.com/gadevsbr/tino/internal/assistente/rooms"
	wa "github.com/gadevsbr/tino/internal/assistente/whatsapp"
	"github.com/gadevsbr/tino/internal/chat"
	"github.com/gadevsbr/tino/internal/session"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"path/filepath"
	"testing"
	"time"
)

func TestLearningHistoryConsentAndLimits(t *testing.T) {
	ctx := context.Background()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	dir := t.TempDir()
	db, err := database.Open(ctx, filepath.Join(dir, "hotel.db"))
	must(err)
	defer db.Close()
	h, err := chat.Open(filepath.Join(dir, "chats.db"))
	must(err)
	defer h.Close()
	mgr, err := session.Open(ctx, dir, "test", false)
	must(err)
	defer mgr.Close()
	id := types.NewJID("5511999999999", types.DefaultUserServer)
	mgr.Client.Store.ID = &id
	guest := types.NewJID("5511888888888", types.DefaultUserServer)
	other := types.NewJID("5511777777777", types.DefaultUserServer)
	core := assistapp.New(rooms.NewRepository(db, time.UTC), conversation.NewRepository(db))
	svc, err := wa.NewWithClient(ctx, config.Config{Timezone: time.UTC, DataDir: dir}, db, core, mgr.Client)
	must(err)
	defer svc.Close()
	c, err := commercial.New(ctx, db, core.PublicQuote)
	must(err)
	a := &App{ctx: ctx, chats: h, mgrs: map[string]*session.Manager{accounts.Comercial: mgr}, hotel: &hotelRuntime{db: db, commercial: c, services: map[string]*wa.Service{accounts.Comercial: svc}}}
	for i, v := range []struct {
		jid      types.JID
		days     int
		question string
	}{{guest, 89, "Tem piscina?"}, {guest, 91, "Tem academia?"}, {guest, 2, "Tem elevador?"}, {other, 1, "Tem restaurante?"}} {
		for j, body := range []string{v.question, "Sim, temos aqui."} {
			msg := &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: v.jid, Sender: v.jid, IsFromMe: j == 1}, ID: fmt.Sprintf("test%d%d", i, j), Timestamp: time.Now().AddDate(0, 0, -v.days).Add(time.Duration(j) * time.Second)}, Message: &waE2E.Message{Conversation: proto.String(body)}}
			must(h.SaveEventAccount(ctx, accounts.Comercial, msg, false))
		}
	}
	_, err = db.Exec("INSERT INTO whatsapp_transport_sent VALUES(?,?)", id.String(), "test21")
	must(err)
	if _, e := a.AnalyzeHistory(id.String(), 90); e == nil {
		t.Fatal("missing consent")
	}
	must(a.SaveLearning(id.String(), false, false, []string{guest.String()}))
	if _, e := a.AnalyzeHistory(id.String(), 91); e == nil {
		t.Fatal("accepted 91 days")
	}
	for _, tc := range [][2]int{{7, 0}, {60, 0}, {90, 1}, {90, 0}} {
		n, e := a.AnalyzeHistory(id.String(), tc[0])
		must(e)
		if n != tc[1] {
			t.Fatal(tc, n)
		}
	}
	page, e := a.LearningData()
	must(e)
	if len(page.Items) != 1 || page.Items[0].Question != "Tem piscina?" || page.Items[0].Status != "pending" {
		t.Fatal(page.Items)
	}
	must(a.ReviewLesson(id.String(), page.Items[0], "approved"))
}

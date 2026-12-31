package chat

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestStoreConversationHistory(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "chats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e := &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: types.NewJID("5511", types.DefaultUserServer), Sender: types.NewJID("5511", types.DefaultUserServer)}, ID: "m1", PushName: "Ana", Timestamp: time.Unix(100, 0)}, Message: &waE2E.Message{Conversation: proto.String("Olá")}}
	if err := s.SaveEvent(context.Background(), e, true); err != nil {
		t.Fatal(err)
	}
	chats, err := s.Conversations(context.Background(), "")
	if err != nil || len(chats) != 1 || chats[0].Unread != 1 {
		t.Fatalf("chats=%#v err=%v", chats, err)
	}
	messages, err := s.Messages(context.Background(), e.Info.Chat.String(), 50)
	if err != nil || len(messages) != 1 || messages[0].Text != "Olá" {
		t.Fatalf("messages=%#v err=%v", messages, err)
	}
	if err := s.UpdateName(context.Background(), e.Info.Chat.String(), "Ana Souza"); err != nil {
		t.Fatal(err)
	}
	chats, err = s.Conversations(context.Background(), "Ana Souza")
	if err != nil || len(chats) != 1 || chats[0].Name != "Ana Souza" {
		t.Fatalf("renamed chats=%#v err=%v", chats, err)
	}
	if err := s.MarkRead(context.Background(), e.Info.Chat.String()); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkUnread(context.Background(), e.Info.Chat.String()); err != nil {
		t.Fatal(err)
	}
	chats, err = s.Conversations(context.Background(), "")
	if err != nil || chats[0].Unread != 1 {
		t.Fatalf("handoff unread=%#v err=%v", chats, err)
	}
}

func TestStoreIgnoresGroupsStatusChannelsAndProtocolMessages(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "chats.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, jid := range []types.JID{types.NewJID("123", types.GroupServer), types.NewJID("status", types.BroadcastServer), types.NewJID("123", types.NewsletterServer)} {
		evt := &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: jid, Sender: jid}, ID: types.MessageID("ignored" + string(rune('a'+i))), Timestamp: time.Now()}, Message: &waE2E.Message{Conversation: proto.String("não listar")}}
		if err := s.SaveEvent(context.Background(), evt, true); err != nil {
			t.Fatal(err)
		}
	}
	private := types.NewJID("5511", types.DefaultUserServer)
	if err := s.SaveEvent(context.Background(), &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: private, Sender: private}, ID: "protocol", Timestamp: time.Now()}, Message: &waE2E.Message{}}, true); err != nil {
		t.Fatal(err)
	}
	chats, err := s.Conversations(context.Background(), "")
	if err != nil || len(chats) != 0 {
		t.Fatalf("fontes internas foram listadas: %#v err=%v", chats, err)
	}
}

func TestLearningPairs(t *testing.T) {
	ctx := context.Background()
	s, e := Open(filepath.Join(t.TempDir(), "chats.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	jid := "5511@s.whatsapp.net"
	for i, body := range []string{"Tem piscina?", "Sim, temos.", "Tem academia?", "Foto", "Sim, temos."} {
		media := ""
		if i == 3 {
			media = "image"
		}
		_, e = s.db.Exec("INSERT INTO chat_messages(id,account_id,chat_jid,sender_jid,body,timestamp,from_me,media_type) VALUES(?,?,?,?,?,?,?,?)", "comercial:"+body+string(rune('a'+i)), "comercial", jid, jid, body, 100+i, i == 1 || i == 4, media)
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, tc := range []struct {
		account string
		start   int64
		want    int
	}{{"comercial", 100, 1}, {"comercial", 101, 0}, {"operacao", 100, 0}} {
		pairs, e := s.LearningPairs(ctx, tc.account, jid, tc.start, 200)
		if e != nil || len(pairs) != tc.want {
			t.Fatal(e, pairs)
		}
	}
}

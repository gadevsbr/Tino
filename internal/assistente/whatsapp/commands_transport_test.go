package whatsapp

import (
	"context"
	"fmt"
	assistapp "github.com/gadevsbr/tino/internal/assistente/app"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/config"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	"github.com/gadevsbr/tino/internal/assistente/database"
	"github.com/gadevsbr/tino/internal/assistente/rooms"
	"github.com/gadevsbr/tino/internal/session"
	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPhoneCommandsThroughAttachedTransport(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, filepath.Join(dir, "hotel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mgr, err := session.Open(ctx, dir, "test", false)
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	owner := types.NewJID("5511999999999", types.DefaultUserServer)
	mgr.Client.Store.ID = &owner
	mgr.Client.Store.LID = types.NewADJID("123456789012345", types.LIDDomain, 61)
	phone := types.NewJID("5511888888888", types.DefaultUserServer)
	cfg := config.Config{Authorized: map[string]struct{}{phone.User: {}}, Timezone: time.UTC, DataDir: dir}
	application := assistapp.New(rooms.NewRepository(db, time.UTC), conversation.NewRepository(db))
	service, err := NewWithClient(ctx, cfg, db, application, mgr.Client)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	replies := make(chan string, 5)
	service.sendOverride = func(_ context.Context, _ types.JID, message *waE2E.Message) (whatsmeow.SendResponse, error) {
		replies <- message.GetConversation()
		return whatsmeow.SendResponse{ID: "reply"}, nil
	}
	for i, source := range []types.MessageSource{{Chat: phone, Sender: phone}, {Chat: mgr.Client.Store.LID.ToNonAD(), Sender: mgr.Client.Store.LID.ToNonAD(), IsFromMe: true}} {
		for _, command := range []string{"menu", "status"} {
			operator := phone.User
			if source.IsFromMe {
				operator = owner.User
			}
			account := service.accountJID()
			if err := service.commercial.Configure(ctx, account, commercial.Config{Mode: commercial.Test, Allowlist: []string{operator}}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT OR IGNORE INTO whatsapp_commercial_tests(account,operator) VALUES (?,?)`, account, operator); err != nil {
				t.Fatal(err)
			}
			for j, text := range []string{"oi", "2"} {
				_, err := service.commercial.Handle(ctx, commercial.Input{Account: account, Contact: commercialTestContact(operator), MessageID: fmt.Sprintf("paused-%d-%s-%d", i, command, j), Text: text, TestSession: true, Now: time.Now()})
				if err != nil {
					t.Fatal(err)
				}
			}
			evt := &events.Message{Info: types.MessageInfo{MessageSource: source, ID: types.MessageID(fmt.Sprintf("command-%d-%s", i, command))}, Message: &waE2E.Message{Conversation: proto.String(command)}}
			if service.AllowsFlow(evt) {
				t.Fatal("operator command admitted to AI flow")
			}
			service.onEvent(evt)
			select {
			case reply := <-replies:
				if strings.TrimSpace(reply) == "" {
					t.Fatal("empty command reply")
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("command %s was swallowed by active commercial test", command)
			}
			var pending int
			if err := db.QueryRow(`SELECT COUNT(*) FROM whatsapp_commercial_tests WHERE account=? AND operator=?`, account, operator).Scan(&pending); err != nil || pending != 0 {
				t.Fatalf("test mode was not ended: %d, %v", pending, err)
			}
		}
	}
	group := types.NewJID("120363000000001", types.GroupServer)
	for _, text := range []string{"menu", "status", "boletos", "101 verde"} {
		id := "ignored-group-" + text
		service.onEvent(&events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: group, Sender: phone, IsGroup: true}, ID: types.MessageID(id)}, Message: &waE2E.Message{Conversation: proto.String(text)}})
		var claimed int
		if err := db.QueryRow(`SELECT COUNT(*) FROM processed_messages WHERE message_id=?`, transportMessageKey(service.accountJID(), phone.User, id)).Scan(&claimed); err != nil || claimed != 0 {
			t.Fatal("group command processed", text, claimed, err)
		}
	}
	select {
	case reply := <-replies:
		t.Fatal("unexpected group reply", reply)
	default:
	}
	if err := service.commercial.Configure(ctx, service.accountJID(), commercial.Config{Mode: commercial.Disabled}); err != nil {
		t.Fatal(err)
	}
	guest := types.NewJID("5511777777777", types.DefaultUserServer)
	evt := &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: guest, Sender: guest}, ID: "guest"}, Message: &waE2E.Message{Conversation: proto.String("ola")}}
	if service.AllowsFlow(evt) {
		t.Fatal("disabled commercial mode admitted an arbitrary message to AI")
	}
	if err := service.commercial.Configure(ctx, service.accountJID(), commercial.Config{Mode: commercial.Public}); err != nil {
		t.Fatal(err)
	}
	if service.AllowsFlow(evt) {
		t.Fatal("public commercial guest must not receive a second generic AI reply")
	}
}

func TestAdministrativeTestCommandPreservesGuestAnswers(t *testing.T) {
	for _, text := range []string{"Menu", "status", "saude", "caixa", "status 101", "extratos", "processar extratos", "gerar relatorio", "boletos", "boleto pago 1", "lembretes boletos desativar"} {
		if !administrativeTestCommand(text) {
			t.Errorf("administrative command swallowed: %q", text)
		}
	}
	for _, text := range []string{"oi", "1", "2", "101", "10/10/2026", "orcamento", "cancelar", "sair", "2 adultos"} {
		if administrativeTestCommand(text) {
			t.Errorf("guest answer mistaken for command: %q", text)
		}
	}
}

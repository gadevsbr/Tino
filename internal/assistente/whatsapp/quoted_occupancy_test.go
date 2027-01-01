package whatsapp

import (
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
	"testing"
)

func TestQuotedOccupancy(t *testing.T) {
	jid := types.NewJID("5511111111111", types.DefaultUserServer)
	body := "Duas suítes casal\nUm casal xm filho de 2 anos"
	info := &waE2E.ContextInfo{Participant: proto.String(jid.String()), QuotedMessage: &waE2E.Message{Conversation: &body}}
	if got := quotedOccupancy(".....", info, jid, types.EmptyJID); got != body {
		t.Fatal(got)
	}
	if got := quotedOccupancy("1", info, jid, types.EmptyJID); got != "1" {
		t.Fatal(got)
	}
	if got := quotedOccupancy("...", info, types.EmptyJID, types.EmptyJID); got != "..." {
		t.Fatal(got)
	}
}

package whatsapp

import (
	"context"
	"strings"
	"testing"

	"github.com/gadevsbr/tino/internal/accounts"
	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func presetService(id string) *Service {
	for _, preset := range accounts.Presets() {
		if preset.ID == id {
			account := preset
			account.Enabled = true
			s := &Service{}
			s.SetAccount(account.ID, account.Label, func() accounts.Account { return account })
			return s
		}
	}
	return nil
}

func TestAccountPermissionPresetsRoute(t *testing.T) {
	comercial := presetService(accounts.Comercial)
	operacao := presetService(accounts.Operacao)
	if comercial.can(accounts.CapFinance) || comercial.can(accounts.CapCommands) {
		t.Fatal("comercial não pode financeiro/comandos")
	}
	if !comercial.can(accounts.CapGuestService) || !comercial.can(accounts.CapApprove) {
		t.Fatal("comercial atende e aprova")
	}
	if operacao.can(accounts.CapGuestService) || operacao.can(accounts.CapApprove) || operacao.can(accounts.CapAnswerUnknown) {
		t.Fatal("operação: sem atendimento, sem aprovação, silêncio pra desconhecido")
	}
	if !operacao.can(accounts.CapFinance) || !operacao.can(accounts.CapCommands) || !operacao.can(accounts.CapInternalAlerts) {
		t.Fatal("operação roda o interno")
	}
}

func TestRefuseNamesAccount(t *testing.T) {
	s := presetService(accounts.Comercial)
	var sent string
	s.sendOverride = func(ctx context.Context, to types.JID, message *waE2E.Message) (whatsmeow.SendResponse, error) {
		sent = message.GetConversation()
		return whatsmeow.SendResponse{}, nil
	}
	s.refuse(context.Background(), types.NewJID("5573999990000", types.DefaultUserServer), "financeiro")
	if !strings.Contains(sent, "Comercial") || !strings.Contains(sent, "financeiro") {
		t.Fatalf("recusa sem conta/capacidade: %q", sent)
	}
}

func TestFinanceTextClassifier(t *testing.T) {
	for _, text := range []string{"caixa hoje", "extrato setembro", "vale do João", "comprovante pix"} {
		if !financeText(text) {
			t.Fatalf("%q devia ser financeiro", text)
		}
	}
	if financeText("status dos quartos") {
		t.Fatal("status não é financeiro")
	}
}

func TestLooksLikeCommand(t *testing.T) {
	if looksLikeCommand("oi, tudo bem? vocês têm quarto pra hoje?") {
		t.Fatal("conversa normal não é comando")
	}
	if !looksLikeCommand("caixa hoje") {
		t.Fatal("caixa hoje é comando")
	}
}

package whatsapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/accounts"
	"github.com/gadevsbr/tino/internal/assistente/bills"
	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/catalog"
	"github.com/gadevsbr/tino/internal/assistente/commands"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/config"
	"github.com/gadevsbr/tino/internal/assistente/extratos"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
	"github.com/gadevsbr/tino/internal/assistente/utils"
	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// Keys match the structured OmniBees result, never inferred from quote prose.
var catalogCategories = func() []catalog.Category {
	var result []catalog.Category
	for _, category := range omnibees.CategoryDefinitions() {
		result = append(result, catalog.Category{ID: category.Key, Name: category.Name})
	}
	return result
}()

func (s *Service) SetGuestAssistant(fn commercial.AssistantFunc) { s.commercial.SetAssistant(fn) }

// SetTranscriber enables guest voice-note transcription. When unset or on
// failure, audio keeps the previous behavior: handoff to a human.
func (s *Service) SetTranscriber(fn func(context.Context, []byte, string) (string, error)) {
	s.transcribe = fn
}

func (s *Service) enableCommercial(ctx context.Context) error {
	if s.app == nil {
		return errors.New("operator application required")
	}
	var err error
	s.commercial, err = commercial.New(ctx, s.domainDB, s.app.PublicQuote)
	if err != nil {
		return err
	}
	s.catalogRepo = catalog.NewRepository(s.domainDB)
	if err := s.catalogRepo.EnsureSchema(ctx); err != nil {
		return err
	}
	s.catalog = catalog.NewService(s.catalogRepo, catalogCategories)
	s.bitzStore = bitz.NewStore(filepath.Join(s.cfg.DataDir, "bitz-config.json"))
	s.bitzJobs, err = bitz.NewJobs(ctx, s.domainDB)
	if err != nil {
		return err
	}
	s.bitzRunner = bitz.NewBrowserRunner()
	if err := s.ensureTransportSchema(ctx); err != nil {
		return err
	}
	// A test session is deliberately ephemeral. After a restart/reconnect the
	// operator must explicitly send "testar atendimento" again.
	if _, err := s.domainDB.ExecContext(ctx, `DELETE FROM whatsapp_commercial_tests`); err != nil {
		return err
	}
	// Context-scoped cap bounds actual downloaded ciphertext, including servers
	// with dishonest or absent Content-Length. Other document downloads retain
	// their existing behavior.
	s.client.SetMediaHTTPClient(&http.Client{Transport: boundedMediaTransport{base: http.DefaultTransport}, Timeout: 45 * time.Second})
	return nil
}

func (s *Service) bitzApprovalCommand(ctx context.Context, sender, text string) bool {
	if s.bitzStore == nil || sender == "" {
		return false
	}
	n := utils.Normalize(text)
	if !strings.HasPrefix(n, "aprovar pre reserva ") && !strings.HasPrefix(n, "aprovar pre-reserva ") {
		return false
	}
	cfg, err := s.bitzStore.Public(ctx)
	return (err == nil && cfg.ApproverPhone != "" && config.SamePhoneNumber(cfg.ApproverPhone, sender)) || s.auth.Allowed(sender)
}

func approvalCode(text string) string {
	n := utils.Normalize(text)
	n = strings.TrimPrefix(n, "aprovar pre reserva ")
	n = strings.TrimPrefix(n, "aprovar pre-reserva ")
	return strings.ToUpper(strings.TrimSpace(n))
}

func (s *Service) paymentConfirmationCommand(ctx context.Context, sender, text string) bool {
	if s.bitzStore == nil || sender == "" {
		return false
	}
	n := utils.Normalize(text)
	if n == "confirmar proprietario" || n == "confirmar proprietário" {
		return false // catalog owner confirmation, not a payment
	}
	if !strings.HasPrefix(n, "confirmar pagamento ") && !strings.HasPrefix(n, "confirmar ") {
		return false
	}
	cfg, err := s.bitzStore.Public(ctx)
	return (err == nil && cfg.ApproverPhone != "" && config.SamePhoneNumber(cfg.ApproverPhone, sender)) || s.auth.Allowed(sender)
}

func paymentConfirmationCode(text string) string {
	n := utils.Normalize(text)
	n = strings.TrimPrefix(n, "confirmar pagamento ")
	n = strings.TrimPrefix(n, "confirmar ")
	return strings.ToUpper(strings.TrimSpace(n))
}

func (s *Service) ensureTransportSchema(ctx context.Context) error {
	_, err := s.domainDB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS whatsapp_transport_sent(account TEXT NOT NULL,message_id TEXT NOT NULL,PRIMARY KEY(account,message_id));
CREATE INDEX IF NOT EXISTS idx_transport_sent_message ON whatsapp_transport_sent(message_id);
CREATE TABLE IF NOT EXISTS whatsapp_catalog_deliveries(account TEXT NOT NULL,contact TEXT NOT NULL,quote_id TEXT NOT NULL,owner TEXT NOT NULL,product_id TEXT NOT NULL,category TEXT NOT NULL,state TEXT NOT NULL,PRIMARY KEY(account,contact,quote_id,owner,product_id));
CREATE TABLE IF NOT EXISTS whatsapp_commercial_tests(account TEXT NOT NULL,operator TEXT NOT NULL,PRIMARY KEY(account,operator));
CREATE TABLE IF NOT EXISTS commercial_payment_proofs(id TEXT PRIMARY KEY,account TEXT NOT NULL,contact TEXT NOT NULL,chat_jid TEXT NOT NULL,media_type TEXT NOT NULL,file_name TEXT NOT NULL,data BLOB NOT NULL,created_at TEXT NOT NULL);`)
	return err
}

func transportMessageKey(parts ...string) string {
	b, _ := json.Marshal(parts)
	h := sha256.Sum256(b)
	return "wa:" + hex.EncodeToString(h[:])
}

func (s *Service) accountJID() string {
	if s.client == nil || s.client.Store == nil || s.client.Store.ID == nil {
		return ""
	}
	return s.client.Store.ID.ToNonAD().String()
}

func (s *Service) wasSent(ctx context.Context, id string) bool {
	if _, ok := s.sent.Load(id); ok {
		return true
	}
	var n int
	err := s.domainDB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM whatsapp_transport_sent WHERE message_id=?)`, id).Scan(&n)
	// A database failure must not turn our own outbound reply into an admin command.
	return err != nil || n > 0
}

func processableMessage(evt *events.Message) bool {
	if evt == nil || evt.Message == nil || evt.Info.ID == "" {
		return false
	}
	validChat := individualJID(evt.Info.Chat) || (evt.Info.IsGroup && evt.Info.Chat.User != "" && evt.Info.Chat.Server == types.GroupServer)
	if !validChat || !individualJID(evt.Info.Sender) {
		return false
	}
	m := evt.Message
	if m.GetProtocolMessage() != nil || m.GetReactionMessage() != nil || m.GetSenderKeyDistributionMessage() != nil {
		return false
	}
	return m.GetConversation() != "" || m.GetExtendedTextMessage() != nil || m.GetImageMessage() != nil || m.GetVideoMessage() != nil || m.GetAudioMessage() != nil || m.GetDocumentMessage() != nil || m.GetProductMessage() != nil
}

// AllowsFlow deliberately blocks the legacy generic responder. Hotel WhatsApp
// traffic is owned by the command transport above and by the explicitly gated
// commercial service; otherwise arbitrary messages would reach the AI fallback.
func (s *Service) AllowsFlow(evt *events.Message) bool {
	return false
}

func individualJID(j types.JID) bool {
	return j.User != "" && (j.Server == types.DefaultUserServer || j.Server == types.LegacyUserServer || j.Server == types.HiddenUserServer)
}

func (s *Service) resolvePhone(ctx context.Context, primary, alternative types.JID) string {
	if phone := phoneUser(primary, alternative); phone != "" {
		return phone
	}
	if primary.Server != types.HiddenUserServer || s.client == nil || s.client.Store == nil || s.client.Store.LIDs == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	pn, err := s.client.Store.LIDs.GetPNForLID(ctx, primary.ToNonAD())
	if err != nil {
		return ""
	}
	return phoneUser(pn, types.EmptyJID)
}

func (s *Service) replyText(ctx context.Context, chat types.JID, text string) {
	if text == "" {
		return
	}
	if _, err := s.sendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(text)}); err != nil {
		slog.Error("commercial reply failed")
	}
}

func phoneArgument(raw string) (string, bool) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "+")
	if len(raw) < 10 || len(raw) > 15 {
		return "", false
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return raw, true
}

func commercialOperatorError(err error) string {
	if err == nil {
		return "erro desconhecido"
	}
	message := strings.TrimSpace(err.Error())
	runes := []rune(message)
	if len(runes) > 300 {
		message = string(runes[:300])
	}
	return message
}

func admitted(cfg commercial.Config, contact string) bool {
	return cfg.Mode == commercial.Public
}

// Return the configured phone spelling when WhatsApp uses the Brazilian
// eight-digit variant. Never apply phone normalization to an unresolved LID.
func commercialContact(cfg commercial.Config, contact string) string {
	if _, valid := phoneArgument(contact); valid && cfg.Mode == commercial.Test {
		for _, number := range cfg.Allowlist {
			if config.SamePhoneNumber(number, contact) {
				return number
			}
		}
	}
	return contact
}

func (s *Service) handleCommercialOperator(ctx context.Context, account, operator, messageID, text string, product *waE2E.ProductMessage, chat types.JID) bool {
	if s.commercial == nil || s.catalog == nil {
		return false
	}
	if !s.bitzApprovalCommand(ctx, operator, text) && !s.paymentConfirmationCommand(ctx, operator, text) && !s.can(accounts.CapGuestService) {
		n := utils.Normalize(text)
		if strings.HasPrefix(n, "comercial") || n == "sair atendimento" || strings.Contains(n, "catalogo") || strings.Contains(n, "testar atendimento") {
			s.refuse(ctx, chat, "atendimento")
			return true
		}
		return false
	}
	n := utils.Normalize(text)
	var reply string
	var err error
	handled := true
	switch {
	case n == "funil" || n == "/funil":
		counts, total, ferr := s.commercial.Funnel(ctx)
		if ferr != nil {
			err = ferr
			break
		}
		labels := []struct{ key, label string }{
			{"new", "Novos"}, {"collecting", "Coletando dados do orçamento"},
			{"quote_sent", "Orçamento enviado"}, {"suite_selected", "Categoria escolhida"},
			{"pre_reservation", "Pré-reserva em andamento"}, {"awaiting_approval", "Aguardando aprovação"},
			{"approved", "Aprovados"}, {"human", "Com atendente humano"},
		}
		var b strings.Builder
		b.WriteString("📊 *Funil do atendimento*\n")
		for _, l := range labels {
			if counts[l.key] > 0 {
				b.WriteString(l.label + ": " + strconv.Itoa(counts[l.key]) + "\n")
			}
		}
		b.WriteString("Total de contatos: " + strconv.Itoa(total))
		reply = b.String()
	case s.paymentConfirmationCommand(ctx, operator, text):
		var job bitz.Job
		job, err = s.bitzJobs.ConfirmPayment(ctx, paymentConfirmationCode(text))
		if err == nil {
			var request *commercial.PreReservation
			request, err = s.commercial.PendingPreReservation(ctx, job.Account, job.Contact)
			// Older test-mode jobs stored the visible phone instead of the
			// isolated commercial contact. Recover those jobs transparently.
			if err == nil && request == nil && !strings.HasPrefix(job.Contact, "operator-test:") {
				request, err = s.commercial.PendingPreReservation(ctx, job.Account, commercialTestContact(job.Contact))
			}
			if err == nil && request == nil {
				err = errors.New("dados da hospedagem nÃ£o encontrados")
			}
			if err == nil {
				var guest types.JID
				guest, err = types.ParseJID(job.ChatJID)
				if err == nil {
					s.runPreReservation(job, guest, *request)
				}
			}
			if err != nil {
				// No Bitz execution started: return the job to a retryable state.
				_ = s.bitzJobs.AwaitingPayment(ctx, job.ID)
			}
		}
		reply = "Pagamento confirmado. Vou tentar criar a prÃ©-reserva no Bitz; se a automaÃ§Ã£o nÃ£o concluir, os operadores receberÃ£o os dados para lanÃ§amento manual."
	case s.bitzApprovalCommand(ctx, operator, text):
		var job bitz.Job
		job, err = s.bitzJobs.Approve(ctx, approvalCode(text))
		if err == nil {
			var cfg bitz.PublicConfig
			cfg, err = s.bitzStore.Public(ctx)
			if err == nil {
				commercialCfg, _ := s.commercial.Configuration(ctx, account)
				finalText := approvedGuestText(commercialCfg, cfg)
				var guest types.JID
				guest, err = types.ParseJID(job.ChatJID)
				if err == nil {
					s.replyText(ctx, guest, finalText)
					var proof commercialProof
					proof, err = s.latestCommercialProof(ctx, job)
					if err == nil && len(proof.Data) > 0 {
						err = s.sendCommercialProof(ctx, guest, "Comprovante validado pela nossa equipe.", proof)
						if err == nil {
							_, err = s.domainDB.ExecContext(ctx, `DELETE FROM commercial_payment_proofs WHERE id=?`, proof.ID)
						}
					}
				}
			}
		}
		reply = "Pré-reserva aprovada. A mensagem final foi enviada ao hóspede."
	case n == "comercial status" || n == "status comercial":
		var cfg commercial.Config
		cfg, err = s.commercial.Configuration(ctx, account)
		reply = fmt.Sprintf("Atendimento comercial: %s.\nPara configurar esta conta: comercial teste <telefone com DDI>, comercial ativar ou comercial desativar.\nCatálogo: configurar catalogo / status catalogo.\nRetomar hóspede: comercial retomar <telefone com DDI>.", cfg.Mode)
	case n == "comercial ativar" || n == "comercial desativar" || strings.HasPrefix(n, "comercial teste "):
		cfg, configErr := s.commercial.Configuration(ctx, account)
		if configErr != nil {
			err = configErr
			break
		}
		cfg = commercialModeConfig(cfg, n)
		if strings.HasPrefix(n, "comercial teste ") {
			phone, valid := phoneArgument(strings.TrimPrefix(n, "comercial teste "))
			if !valid {
				s.replyText(ctx, chat, "Use comercial teste <telefone com DDI, somente números>.")
				return true
			}
			cfg.Allowlist = []string{phone}
		}
		err = s.commercial.Configure(ctx, account, cfg)
		if err == nil {
			_, err = s.domainDB.ExecContext(ctx, `DELETE FROM whatsapp_commercial_tests WHERE account=?`, account)
		}
		reply = fmt.Sprintf("Atendimento comercial: %s nesta conta. O catálogo deve ser configurado nesta conta. Para testar como operador, inclua seu número no modo teste e envie testar atendimento; para voltar, sair atendimento.", cfg.Mode)
	case strings.HasPrefix(n, "comercial retomar "):
		contact, valid := resumeArgument(strings.TrimPrefix(n, "comercial retomar "))
		if !valid {
			s.replyText(ctx, chat, "Use comercial retomar <telefone com DDI ou identificador do aviso>.")
			return true
		}
		var cfg commercial.Config
		cfg, err = s.commercial.Configuration(ctx, account)
		if err == nil {
			err = s.commercial.Resume(ctx, account, commercialContact(cfg, contact))
		}
		reply = "Atendimento automático retomado para esse contato."
	case n == "sair atendimento":
		_, err = s.domainDB.ExecContext(ctx, `DELETE FROM whatsapp_commercial_tests WHERE account=? AND operator=?`, account, operator)
		if err == nil {
			err = s.commercial.Reset(ctx, account, commercialTestContact(operator))
		}
		reply = "Teste encerrado. Comandos operacionais disponíveis."
	case n == "testar atendimento":
		var cfg commercial.Config
		cfg, err = s.commercial.Configuration(ctx, account)
		if err == nil && cfg.Mode != commercial.Test {
			s.replyText(ctx, chat, "Ative o modo comercial de teste antes de enviar testar atendimento.")
			return true
		}
		if err == nil {
			_, err = s.domainDB.ExecContext(ctx, `INSERT OR IGNORE INTO whatsapp_commercial_tests(account,operator) VALUES (?,?)`, account, operator)
		}
		if err == nil {
			err = s.commercial.Reset(ctx, account, commercialTestContact(operator))
		}
		reply = "Teste comercial iniciado em sessão separada. Envie oi para começar; sair atendimento volta aos comandos operacionais."
	case strings.HasPrefix(n, "testar produto "):
		index, parseErr := strconv.Atoi(strings.TrimPrefix(n, "testar produto "))
		if parseErr != nil || index < 1 || index > len(catalogCategories) {
			s.replyText(ctx, chat, "Use testar produto <número da categoria de configurar catalogo>.")
			return true
		}
		var entry catalog.Entry
		entry, err = s.catalogRepo.Get(ctx, account, catalogCategories[index-1].ID)
		if err == nil {
			err = s.sendCatalogProduct(ctx, chat, entry)
		}
		reply = "Produto enviado somente para esta conversa."
	default:
		handled = false
	}
	if handled {
		if err != nil {
			reply = "Não foi possível concluir a operação comercial: " + commercialOperatorError(err)
			slog.Error("commercial operator operation failed", "error", err)
		}
		s.replyText(ctx, chat, reply)
		return true
	}
	input := catalog.Input{AccountJID: account, OperatorJID: operator, ChatJID: chat.ToNonAD().String(), Text: text, Authorized: true, Product: product}
	if product != nil {
		accept, checkErr := s.catalog.AcceptsProduct(ctx, account, operator, input.ChatJID)
		if checkErr != nil {
			s.replyText(ctx, chat, "Não foi possível consultar a configuração do catálogo.")
			return true
		}
		if !accept {
			s.replyText(ctx, chat, "Envie configurar catalogo antes de compartilhar o produto.")
			return true
		}
		input.Image, err = s.downloadProductImage(ctx, product)
		if err != nil {
			s.replyText(ctx, chat, "Não consegui receber a foto do produto. Compartilhe novamente um produto com foto JPEG/PNG de até 5 MB.")
			return true
		}
		if s.accountJID() != account {
			s.replyText(ctx, chat, "A conta do WhatsApp mudou durante a configuração. Inicie configurar catalogo novamente na conta atual.")
			return true
		}
	}
	result, err := s.catalog.Handle(ctx, input)
	if err != nil {
		s.replyText(ctx, chat, "Não foi possível concluir a configuração do catálogo. Tente novamente.")
		return true
	}
	if result.Handled {
		s.replyText(ctx, chat, result.Text)
		return true
	}
	var testing int
	err = s.domainDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM whatsapp_commercial_tests WHERE account=? AND operator=?`, account, operator).Scan(&testing)
	if err != nil {
		return true
	}
	if testing > 0 {
		if administrativeTestCommand(text) {
			_, err = s.domainDB.ExecContext(ctx, `DELETE FROM whatsapp_commercial_tests WHERE account=? AND operator=?`, account, operator)
			if err == nil {
				err = s.commercial.Reset(ctx, account, commercialTestContact(operator))
			}
			if err != nil {
				slog.Error("end commercial test for operational command", "error", err)
				s.replyText(ctx, chat, "Não consegui encerrar o teste de atendimento. Tente sair atendimento e reenvie o comando.")
				return true
			}
			return false
		}
		s.handleGuestAs(ctx, account, commercialTestContact(operator), operator, messageID, text, chat, true, false)
		return true
	}
	return false
}

func approvedGuestText(commercialCfg commercial.Config, bitzCfg bitz.PublicConfig) string {
	if text := strings.TrimSpace(commercialCfg.FinalMessage4); text != "" {
		return text
	}
	return bitzCfg.ApprovedText
}

// Named operational commands exit the operator's guest simulation. Numeric
// answers and quote controls remain inputs of that isolated simulation.
func administrativeTestCommand(text string) bool {
	if bills.IsCommand(text) {
		return true
	}
	n := utils.Normalize(text)
	_, weekly, _ := extratos.ParseWeeklyCommand(text, time.Now())
	if isReportCommand(text) || n == "extratos" || n == "processar extratos" || n == "cancelar extratos" || weekly {
		return true
	}
	switch commands.Parse(text).Kind {
	case commands.Unknown, commands.StartQuote, commands.Pause, commands.Continue, commands.Skip:
		return false
	case commands.RoomQuery:
		return strings.HasPrefix(n, "status ") || strings.HasPrefix(n, "quarto ")
	default:
		return true
	}
}

func commercialModeConfig(current commercial.Config, normalizedCommand string) commercial.Config {
	current.Allowlist = nil
	switch {
	case normalizedCommand == "comercial ativar":
		current.Mode = commercial.Public
	case strings.HasPrefix(normalizedCommand, "comercial teste "):
		current.Mode = commercial.Test
	default:
		current.Mode = commercial.Disabled
	}
	return current
}

func resumeArgument(raw string) (string, bool) {
	if phone, ok := phoneArgument(raw); ok {
		return phone, true
	}
	j, err := types.ParseJID(raw)
	return j.ToNonAD().String(), err == nil && j.Server == types.HiddenUserServer && j.User != ""
}

func (s *Service) handleGuest(ctx context.Context, account, contact, messageID, text string, chat types.JID, audio bool) {
	s.handleGuestAs(ctx, account, contact, contact, messageID, text, chat, false, audio)
}

// handleGuestAudio transcribes a voice note and treats it as typed text.
// Any failure keeps the previous behavior: handoff to a human.
func (s *Service) handleGuestAudio(ctx context.Context, account, contact, messageID, text string, chat types.JID, audioMsg *waE2E.AudioMessage) {
	if audioMsg != nil && s.transcribe != nil && s.client != nil {
		if data, err := s.client.Download(ctx, audioMsg); err == nil {
			if transcript, terr := s.transcribe(ctx, data, audioMsg.GetMimetype()); terr == nil && strings.TrimSpace(transcript) != "" {
				s.handleGuestAs(ctx, account, contact, contact, messageID, transcript, chat, false, false)
				return
			}
		}
	}
	s.handleGuestAs(ctx, account, contact, contact, messageID, text, chat, false, audioMsg != nil)
}

func commercialTestContact(operator string) string {
	return "operator-test:" + operator
}

func (s *Service) commercialTestActive(ctx context.Context, account, operator string) bool {
	var testing int
	return s.domainDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM whatsapp_commercial_tests WHERE account=? AND operator=?`, account, operator).Scan(&testing) == nil && testing > 0
}

func (s *Service) handleGuestAs(ctx context.Context, account, stateContact, displayContact, messageID, text string, chat types.JID, testSession, audio bool) {
	if s.commercial == nil {
		return
	}
	cfg, err := s.commercial.Configuration(ctx, account)
	if err != nil {
		slog.Error("commercial configuration unavailable")
		return
	}
	if !testSession {
		stateContact = commercialContact(cfg, stateContact)
		displayContact = stateContact
	}
	if !testSession && !admitted(cfg, stateContact) {
		return
	}
	ctx = commercial.WithSearchNotice(ctx, func(body string) error {
		_, err := s.sendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(body)})
		return err
	})
	result, err := s.commercial.Handle(ctx, commercial.Input{Account: account, Contact: stateContact, MessageID: messageID, Text: text, Now: time.Now(), TestSession: testSession, Audio: audio})
	if err != nil {
		slog.Error("commercial guest handling failed")
		if s.markUnread != nil {
			_ = s.markUnread(ctx, chat.String())
		}
		if s.auth != nil {
			for _, number := range s.auth.Numbers() {
				s.replyText(ctx, types.NewJID(number, types.DefaultUserServer), "⚠️ Atendimento automático falhou. Confira a conversa e assuma manualmente. Contato: "+displayContact)
			}
		}
		return
	}
	if !result.Handled {
		return
	}
	if result.Handoff {
		if s.markUnread != nil {
			_ = s.markUnread(ctx, chat.String())
		}
		// Only structured context is included, never the raw guest message.
		notice := "🔔 Atendimento humano necessário.\nContato: " + displayContact
		if result.HandoffSummary != "" {
			notice += "\n" + result.HandoffSummary
		}
		notice += "\nO automático está pausado até retomada explícita.\nPara retomar: comercial retomar " + displayContact
		for _, number := range s.auth.Numbers() {
			s.replyText(ctx, types.NewJID(number, types.DefaultUserServer), notice)
		}
	}
	if result.GroupRequest != "" {
		destination := cfg.GroupPhone
		if destination == "" {
			destination = "5573988240413"
		}
		notice := result.GroupRequest + "\nContato solicitante: " + displayContact
		if _, err := s.sendMessage(ctx, types.NewJID(destination, types.DefaultUserServer), &waE2E.Message{Conversation: proto.String(notice)}); err != nil {
			slog.Error("group quote forwarding failed")
			s.replyText(ctx, chat, "Não consegui encaminhar ao setor de grupos agora. Um atendente humano continuará por aqui.")
			if s.markUnread != nil {
				_ = s.markUnread(ctx, chat.String())
			}
			return
		}
	}
	if result.Text == "" && len(result.Messages) == 0 && len(result.Categories) == 0 && result.SelectionPrompt == "" && result.PreReservation == nil && len(result.AfterCatalog) == 0 && len(result.AfterSelection) == 0 {
		return
	}
	if ctx.Err() != nil || (ctx.Value(openingWaited{}) == nil && len(result.Categories) == 0 && !s.waitGuestReply(ctx, chat)) {
		return
	}
	if result.Text != "" {
		if _, err := s.sendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(result.Text)}); err != nil {
			slog.Error("commercial quote reply failed")
			return
		}
	}
	for _, body := range result.Messages {
		if strings.EqualFold(strings.TrimSpace(body), "mensagem 1") || strings.EqualFold(strings.TrimSpace(body), "mensagem 2") {
			continue
		}
		if strings.TrimSpace(body) == "" {
			continue
		}
		if _, err := s.sendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(body)}); err != nil {
			slog.Error("commercial sequence reply failed")
			return
		}
	}
	if len(result.Categories) > 0 && s.can(accounts.CapQuote) {
		if err := s.sendQuoteProducts(ctx, account, stateContact, messageID, chat, result.Categories); err != nil {
			s.commercial.RecordFailure(ctx, "catalog", account, stateContact, err)
			slog.Error("commercial catalog delivery incomplete")
			s.replyText(ctx, chat, "Não consegui enviar todos os produtos do catálogo. O orçamento acima continua disponível; a equipe pode ajudar com as fotos.")
		}
	}
	for _, body := range result.AfterCatalog {
		if strings.TrimSpace(body) == "" {
			continue
		}
		if _, err := s.sendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(body)}); err != nil {
			slog.Error("commercial after-catalog reply failed")
			return
		}
	}
	if strings.TrimSpace(result.SelectionPrompt) != "" {
		if _, err := s.sendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(result.SelectionPrompt)}); err != nil {
			slog.Error("commercial category prompt failed")
			return
		}
		if !testSession && cfg.Mode == commercial.Public && individualJID(chat) && len(result.Categories) > 0 && len(result.Messages) > 0 && !result.Handoff && allowedSend(ctx) {
			if err := s.commercial.QuoteDelivered(ctx, account, stateContact, messageID, chat.ToNonAD().String(), time.Now()); err != nil {
				slog.Error("schedule quote reminders", "error", err)
			}
		}
	}
	if strings.TrimSpace(result.AfterSelection) != "" {
		if _, err := s.sendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(result.AfterSelection)}); err != nil {
			slog.Error("commercial payment instruction failed")
		}
	}
}

func (s *Service) waitGuestReply(ctx context.Context, chat types.JID) bool {
	delay := s.guestReplyDelay
	if delay <= 0 {
		return true
	}
	if s.client != nil && s.client.IsLoggedIn() {
		_ = s.client.SendChatPresence(ctx, chat, types.ChatPresenceComposing, types.ChatPresenceMediaText)
		defer func() {
			_ = s.client.SendChatPresence(context.Background(), chat, types.ChatPresencePaused, types.ChatPresenceMediaText)
		}()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *Service) queuePreReservation(ctx context.Context, account, contact, messageID string, chat types.JID) (bitz.Job, error) {
	if !s.can(accounts.CapCreatePreReserve) {
		return bitz.Job{}, errors.New("esta conta não tem permissão para criar pré-reserva")
	}
	jobID := transportMessageKey("bitz", account, contact, messageID)
	job, claimed, err := s.bitzJobs.Claim(ctx, jobID, account, contact, chat.ToNonAD().String())
	if err != nil {
		return bitz.Job{}, err
	}
	if !claimed {
		return job, nil
	}
	if err := s.bitzJobs.AwaitingPayment(ctx, job.ID); err != nil {
		return bitz.Job{}, err
	}
	job.Status = bitz.JobAwaitingPayment
	return job, nil
}

func (s *Service) runPreReservation(job bitz.Job, chat types.JID, request commercial.PreReservation) {
	account, contact := job.Account, job.Contact
	categories := make([]bitz.RoomCategory, len(request.Categories))
	for i, category := range request.Categories {
		categories[i] = bitz.RoomCategory{Key: category.Key, SourceKey: category.SourceKey, Name: category.Name}
	}
	go func() {
		s.bitzMu.Lock()
		defer s.bitzMu.Unlock()
		ctx := context.Background()
		publicCfg, publicErr := s.bitzStore.Public(ctx)
		cfg, password, runErr := s.bitzStore.Credentials(ctx)
		if publicErr != nil && runErr == nil {
			runErr = publicErr
		}
		if runErr == nil {
			runErr = s.applyRoomAllocationPolicy(ctx, categories)
		}
		if runErr == nil {
			runErr = s.bitzRunner.Create(ctx, cfg, password, bitz.ReservationRequest{ID: job.ID, CheckIn: request.CheckIn, CheckOut: request.CheckOut, Categories: categories})
		}
		if runErr != nil {
			_ = s.bitzJobs.ManualReview(ctx, job.ID, runErr)
			s.commercial.RecordFailure(ctx, "bitz", account, contact, runErr)
			details := strings.Replace(preReservationNotice(job.Code, contact, request), "✅ *Pré-reserva criada no Bitz*", "📋 *Dados para pré-reserva manual*", 1)
			notice := "⚠️ *A automação do Bitz não concluiu*\n\n" + details + "\n\nMotivo técnico: " + operatorSafeBitzError(runErr)
			phones := s.reservationOperatorPhones(publicCfg.ApproverPhone)
			for _, phone := range phones {
				if err := s.sendTextToPhone(ctx, phone, notice); err != nil {
					slog.Error("Bitz failure notice delivery failed", "error", err)
				}
			}
			s.sendApprovalCopy(ctx, phones, notice)
			if s.markUnread != nil {
				_ = s.markUnread(ctx, chat.String())
			}
			slog.Error("Bitz pre-reservation failed")
			return
		}
		if err := s.bitzJobs.AwaitingApproval(ctx, job.ID); err != nil {
			slog.Error("persist Bitz approval state")
			return
		}
		notice := preReservationNotice(job.Code, contact, request)
		phones := s.reservationOperatorPhones(cfg.ApproverPhone)
		for _, phone := range phones {
			if err := s.sendTextToPhone(ctx, phone, notice); err != nil {
				slog.Error("Bitz approval notice delivery failed", "error", err)
				if s.markUnread != nil {
					_ = s.markUnread(ctx, chat.String())
				}
			}
		}
		s.sendApprovalCopy(ctx, phones, notice)
	}()
}

func (s *Service) reservationOperatorPhones(approver string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, phone := range append(s.auth.Numbers(), approver) {
		phone, ok := phoneArgument(phone)
		if ok && !seen[phone] {
			seen[phone] = true
			result = append(result, phone)
		}
	}
	return result
}

func (s *Service) applyRoomAllocationPolicy(ctx context.Context, categories []bitz.RoomCategory) error {
	type pool struct {
		configured, eligible []int
		demand               int
	}
	pools := make(map[string]*pool)
	for _, category := range categories {
		key := category.SourceKey
		if key == "" {
			key = category.Key
		}
		p := pools[key]
		if p == nil {
			configured, eligible, err := s.rooms.BitzAllocationCandidates(ctx, key)
			if err != nil {
				return err
			}
			p = &pool{configured: configured, eligible: eligible}
			pools[key] = p
		}
		p.demand++
	}
	for key, p := range pools {
		// No configured mapping keeps backward compatibility while the hotel
		// classifies its inventory in the UI. Once mapped, the local block applies.
		if len(p.configured) > 0 && len(p.eligible) < p.demand {
			return fmt.Errorf("categoria %s: %d quarto(s) solicitado(s), mas somente %d UH(s) não interditada(s)", key, p.demand, len(p.eligible))
		}
	}
	for i := range categories {
		key := categories[i].SourceKey
		if key == "" {
			key = categories[i].Key
		}
		if p := pools[key]; p != nil && len(p.configured) > 0 {
			categories[i].AllowedRooms = append([]int(nil), p.eligible...)
		}
	}
	return nil
}

func preReservationNotice(code, contact string, request commercial.PreReservation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "✅ *Pré-reserva criada no Bitz*\n\nCódigo: *%s*\n%s", code, reservationSummary(contact, request))
	fmt.Fprintf(&b, "\n\nComprovante: *recebido e encaminhado para validação*\n")
	fmt.Fprintf(&b, "\nFinalize o atendimento e, quando estiver tudo certo, responda:\n*aprovar pre-reserva %s*", code)
	return b.String()
}

func reservationSummary(contact string, request commercial.PreReservation) string {
	guest := strings.TrimSpace(contact)
	if _, ok := phoneArgument(guest); ok {
		guest = "+" + guest
	}
	var b strings.Builder
	fmt.Fprintf(&b, "WhatsApp do hóspede: *%s*\nPeríodo: *%s a %s*\n", guest, request.CheckIn, request.CheckOut)
	var total int64
	if len(request.Rooms) > 0 {
		b.WriteString("\n*Resumo da hospedagem*\n")
		for i, room := range request.Rooms {
			category := "Categoria não informada"
			var value int64
			if i < len(request.Categories) && strings.TrimSpace(request.Categories[i].Name) != "" {
				category = request.Categories[i].Name
				value = request.Categories[i].TotalCents
				total += value
			}
			fmt.Fprintf(&b, "\n*Quarto %d — %s*\nValor: *%s*\n%d adulto(s)", i+1, category, formatCommercialBRL(value), room.Adults)
			if len(room.Ages) == 0 {
				b.WriteString("\nSem crianças")
			} else {
				fmt.Fprintf(&b, "\n%d criança(s): %s", len(room.Ages), formatChildAges(room.Ages))
			}
			b.WriteByte('\n')
		}
	} else {
		fmt.Fprintf(&b, "\nQuartos: *%d*\n", len(request.Categories))
		for _, category := range request.Categories {
			total += category.TotalCents
		}
	}
	fmt.Fprintf(&b, "\n*Valor total: %s*", formatCommercialBRL(total))
	return b.String()
}

func reservationTotal(request commercial.PreReservation) int64 {
	var total int64
	for _, category := range request.Categories {
		total += category.TotalCents
	}
	return total
}

func formatCommercialBRL(cents int64) string {
	whole := strconv.FormatInt(cents/100, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	return fmt.Sprintf("R$ %s,%02d", whole, cents%100)
}

func formatChildAges(ages []int) string {
	parts := make([]string, len(ages))
	for i, age := range ages {
		unit := "anos"
		if age == 1 {
			unit = "ano"
		}
		parts[i] = fmt.Sprintf("%d %s", age, unit)
	}
	return strings.Join(parts, ", ")
}

func (s *Service) sendTextToPhone(ctx context.Context, phone, body string) error {
	phone, ok := phoneArgument(phone)
	if !ok {
		return errors.New("telefone de destino inválido")
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	result, err := s.client.IsOnWhatsApp(lookupCtx, []string{"+" + phone})
	if err != nil {
		return fmt.Errorf("consultar destino no WhatsApp: %w", err)
	}
	if len(result) != 1 || !result[0].IsIn || result[0].JID.IsEmpty() {
		return errors.New("telefone de destino não está registrado no WhatsApp")
	}
	_, err = s.sendMessage(ctx, result[0].JID, &waE2E.Message{Conversation: proto.String(body)})
	return err
}

func operatorSafeBitzError(err error) string {
	if err == nil {
		return "erro desconhecido"
	}
	message := err.Error()
	if len(message) > 300 {
		message = message[:300]
	}
	return message
}

// Claim before sending: a crash or an ambiguous network failure must never
// automatically duplicate a product. The owner/product snapshot is durable.
func (s *Service) sendQuoteProducts(ctx context.Context, account, contact, quoteID string, chat types.JID, categories []omnibees.Category) error {
	var failures []error
	for _, category := range categories {
		entry, err := s.catalogRepo.Get(ctx, account, category.Key)
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				failures = append(failures, err)
			}
			continue
		}
		productID := entry.Payload.GetProduct().GetProductID()
		res, err := s.domainDB.ExecContext(ctx, `INSERT OR IGNORE INTO whatsapp_catalog_deliveries(account,contact,quote_id,owner,product_id,category,state) VALUES (?,?,?,?,?,?,'attempted')`, account, contact, quoteID, entry.OwnerJID, productID, category.Key)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		n, err := res.RowsAffected()
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if n == 0 {
			continue
		}
		if err := s.sendCatalogProduct(ctx, chat, entry); err != nil {
			failures = append(failures, err)
			continue
		}
		_, err = s.domainDB.ExecContext(ctx, `UPDATE whatsapp_catalog_deliveries SET state='sent' WHERE account=? AND contact=? AND quote_id=? AND owner=? AND product_id=?`, account, contact, quoteID, entry.OwnerJID, productID)
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s *Service) sendCatalogProduct(ctx context.Context, chat types.JID, entry catalog.Entry) error {
	if !individualJID(chat) || entry.Payload == nil || entry.Payload.GetProduct() == nil || len(entry.Image) == 0 || len(entry.Image) > catalog.MaxImageBytes {
		return errors.New("invalid catalog delivery")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	thumbnail, width, height, err := productThumbnail(entry.Image)
	if err != nil {
		return err
	}
	upload := s.uploadOverride
	if upload == nil {
		upload = s.client.Upload
	}
	up, err := upload(ctx, entry.Image, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	payload := proto.Clone(entry.Payload).(*waE2E.ProductMessage)
	payload.Product.ProductImage = &waE2E.ImageMessage{URL: proto.String(up.URL), DirectPath: proto.String(up.DirectPath), MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: proto.Uint64(up.FileLength), Mimetype: proto.String(http.DetectContentType(entry.Image))}
	payload.Product.ProductImage.JPEGThumbnail = thumbnail
	payload.Product.ProductImage.Width = proto.Uint32(width)
	payload.Product.ProductImage.Height = proto.Uint32(height)
	_, err = s.sendMessage(ctx, chat, &waE2E.Message{ProductMessage: payload})
	return err
}

func (s *Service) runQuoteReminders(ctx context.Context, now time.Time) {
	if s.commercial == nil || s.client == nil || s.guard == nil || !s.guard.Ready() || !s.client.IsConnected() || !s.client.IsLoggedIn() || !s.can(accounts.CapGuestService) || !s.can(accounts.CapQuote) {
		return
	}
	account := s.accountJID()
	if account == "" {
		return
	}
	err := s.commercial.RunFollowups(ctx, account, now.In(s.cfg.Timezone), func(contact, raw, body string, current func() bool) error {
		chat, e := types.ParseJID(raw)
		if e != nil || !individualJID(chat) || s.identity(ctx, chat) != contact {
			return context.Canceled
		}
		safe, ok := s.protectGuest(ctx, account, contact, time.Now())
		if !ok {
			return context.Canceled
		}
		limited, cancel := context.WithTimeout(safe, 20*time.Second)
		defer cancel()
		guarded := context.WithValue(limited, guestCheck{}, func() bool { return allowedSend(safe) && s.can(accounts.CapQuote) && current() })
		_, e = s.sendMessage(guarded, chat, &waE2E.Message{Conversation: proto.String(body)})
		return e
	})
	if err != nil {
		slog.Error("quote reminders", "error", err)
	}
}

// Each WhatsApp account has its own recipient identity. Do not run the
// hotel's operational tasks again on the commercial account.
func (s *Service) RunQuoteReminderLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runQuoteReminders(ctx, time.Now())
		}
	}
}

// Only reuse the guest's own room description when the reply consists of
// punctuation. Never treat a quoted confirmation or a bot prompt as input.
func quotedOccupancy(text string, info *waE2E.ContextInfo, sender, alt types.JID) string {
	if info == nil || strings.Trim(text, " .…!?\n\t") != "" || strings.TrimSpace(text) == "" {
		return text
	}
	author, err := types.ParseJID(info.GetParticipant())
	if err != nil || !individualJID(author) || (author.ToNonAD() != sender.ToNonAD() && author.ToNonAD() != alt.ToNonAD()) {
		return text
	}
	q := info.GetQuotedMessage()
	body := q.GetConversation()
	if body == "" {
		body = q.GetExtendedTextMessage().GetText()
	}
	normalized := utils.Normalize(body)
	if len(body) <= 1200 && (strings.Contains(normalized, "quarto") || strings.Contains(normalized, "suite")) && (strings.Contains(normalized, "casal") || strings.Contains(normalized, "adult") || strings.Contains(normalized, "crianca")) {
		return body
	}
	return text
}

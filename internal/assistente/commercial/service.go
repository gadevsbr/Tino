// Package commercial provides the guest-only conversation boundary. Transport
// must route only private inbound guest messages here, with canonical identities.
package commercial

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gadevsbr/tino/internal/assistente/hotelpolicy"
	"github.com/gadevsbr/tino/internal/assistente/utils"
	"hash/fnv"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/omnibees"
)

type Mode string

const (
	Disabled Mode = "disabled"
	Test     Mode = "test"
	Public   Mode = "public"
)

type Config struct {
	Activated     int64    `json:"activated,omitempty"`
	Epoch         int64    `json:"epoch"`
	Mode          Mode     `json:"mode"`
	Allowlist     []string `json:"allowlist"`
	GroupPhone    string   `json:"group_phone"`
	FinalMessage1 string   `json:"final_message_1"`
	FinalMessage2 string   `json:"final_message_2"`
	FinalMessage3 string   `json:"final_message_3"`
	FinalMessage4 string   `json:"final_message_4"`
}
type Input struct {
	Account, Contact, MessageID, Text string
	Now                               time.Time
	Audio                             bool
	// TestSession is set only by the authenticated operator transport. It lets
	// an isolated synthetic contact exercise test mode without reusing the
	// configured guest's conversation state.
	TestSession bool
}
type Reply struct {
	Text             string
	Messages         []string
	Handled, Handoff bool
	HandoffSummary   string
	GroupRequest     string
	SelectionPrompt  string
	AfterCatalog     []string
	AfterSelection   string
	Categories       []omnibees.Category
	SelectedCategory *omnibees.Category
	PreReservation   *PreReservation
}
type QuoteRoom struct {
	Adults     int                 `json:"adults"`
	Ages       []int               `json:"ages"`
	Categories []omnibees.Category `json:"categories"`
}
type QuotePlan struct {
	CheckIn, CheckOut string
	Rooms             []QuoteRoom
}
type PreReservation struct {
	CheckIn, CheckOut string
	Categories        []omnibees.Category
	Rooms             []QuoteRoom
}
type QuoteReply struct {
	Progress     bool
	DatePrompt   bool
	Exact        bool
	Handoff      bool
	Text         string
	Messages     []string
	Active       bool
	Categories   []omnibees.Category
	GroupRequest string
	Plan         *QuotePlan
}
type QuoteFunc func(context.Context, string, string, string) (QuoteReply, error)

type Service struct {
	BeforeActivation func(context.Context, string, time.Time) error
	assistantMu      sync.RWMutex
	assistant        AssistantFunc
	configLock       sync.Mutex
	db               *sql.DB
	quote            QuoteFunc
	locks            [64]sync.Mutex
}

type PipelineContact struct {
	Account, Contact, Stage, LastSeen, CheckIn, CheckOut string
	Paused, QuoteActive, AwaitingChoice                  bool
	Adults, Children, Rooms                              int
	Categories, SelectedCategories                       []string
	PreReservationCode, PreReservationStatus             string
}

type IntegrationFailure struct {
	ID                                    int64
	Source, Account, Contact, Message, At string
}

func (s *Service) SetAssistant(fn AssistantFunc) {
	s.assistantMu.Lock()
	s.assistant = fn
	s.assistantMu.Unlock()
}
func (s *Service) Assistant() AssistantFunc {
	s.assistantMu.RLock()
	defer s.assistantMu.RUnlock()
	return s.assistant
}

type state struct {
	Repeated         int                 `json:"repeated,omitempty"`
	PreviousPrompt   string              `json:"previous_prompt,omitempty"`
	LastPrompt       string              `json:"last_prompt,omitempty"`
	ConfigEpoch      int64               `json:"config_epoch"`
	LastSeen         time.Time           `json:"last_seen"`
	Paused           bool                `json:"paused"`
	QuoteActive      bool                `json:"quote_active"`
	QuotedAt         time.Time           `json:"quoted_at"`
	Categories       []omnibees.Category `json:"categories"`
	SelectedCategory *omnibees.Category  `json:"selected_category,omitempty"`
	AwaitingChoice   bool                `json:"awaiting_choice"`
	Plan             *QuotePlan          `json:"plan,omitempty"`
	SelectedRooms    []omnibees.Category `json:"selected_rooms,omitempty"`
	AwaitingProof    bool                `json:"awaiting_proof"`
}

const defaultGroupPhone = "5573988240413"

// New creates only this package's tables, without changing domain migrations.
// Construct one service per running transport and reuse it for all messages.
func New(ctx context.Context, db *sql.DB, quote QuoteFunc) (*Service, error) {
	if db == nil || quote == nil {
		return nil, errors.New("banco e fluxo de orçamento são obrigatórios")
	}
	_, err := db.ExecContext(ctx, learningSchema+followupSchema+`CREATE TABLE IF NOT EXISTS guest_ownership (
 account TEXT NOT NULL, contact TEXT NOT NULL, reason TEXT NOT NULL, changed INTEGER NOT NULL, PRIMARY KEY(account,contact));
 CREATE TABLE IF NOT EXISTS commercial_config (
	 account TEXT PRIMARY KEY, config TEXT NOT NULL);
	 CREATE TABLE IF NOT EXISTS commercial_contacts (
	 account TEXT NOT NULL, contact TEXT NOT NULL, state TEXT NOT NULL,
	 PRIMARY KEY(account,contact));
	 CREATE TABLE IF NOT EXISTS commercial_messages (
	 account TEXT NOT NULL, contact TEXT NOT NULL, message_id TEXT NOT NULL,
	 PRIMARY KEY(account,contact,message_id));
	 CREATE TABLE IF NOT EXISTS integration_failures (
	 id INTEGER PRIMARY KEY, source TEXT NOT NULL, account TEXT NOT NULL DEFAULT '',
	 contact TEXT NOT NULL DEFAULT '', message TEXT NOT NULL, created_at TEXT NOT NULL);`)
	if err != nil {
		return nil, err
	}
	return &Service{db: db, quote: quote}, nil
}

func (s *Service) RecordFailure(ctx context.Context, source, account, contact string, cause error) {
	if cause == nil {
		return
	}
	message := cause.Error()
	if len(message) > 1000 {
		message = message[:1000]
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO integration_failures(source,account,contact,message,created_at) VALUES(?,?,?,?,?)`, strings.ToLower(strings.TrimSpace(source)), account, contact, message, time.Now().UTC().Format(time.RFC3339Nano))
}

func (s *Service) Failures(ctx context.Context, limit int) ([]IntegrationFailure, error) {
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,source,account,contact,message,created_at FROM integration_failures ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []IntegrationFailure{}
	for rows.Next() {
		var item IntegrationFailure
		if err := rows.Scan(&item.ID, &item.Source, &item.Account, &item.Contact, &item.Message, &item.At); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) runQuote(ctx context.Context, account, contact, text string) (QuoteReply, error) {
	reply, err := s.quote(ctx, account, contact, text)
	if err != nil {
		s.RecordFailure(ctx, "omnibees", account, contact, err)
	}
	return reply, err
}

func (s *Service) trackedAssistant(account, contact string) AssistantFunc {
	base := s.Assistant()
	if base == nil {
		return nil
	}
	return func(ctx context.Context, request DialogueRequest) (DialogueAnswer, error) {
		answer, err := base(ctx, request)
		if err != nil {
			s.RecordFailure(ctx, "ai", account, contact, err)
		}
		return answer, err
	}
}

func validIdentity(account, contact string) error {
	if strings.TrimSpace(account) == "" || strings.TrimSpace(contact) == "" {
		return errors.New("conta e contato obrigatórios")
	}
	return nil
}
func (s *Service) lock(account, contact string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(account + "\x00" + contact))
	m := &s.locks[h.Sum32()%uint32(len(s.locks))]
	m.Lock()
	return m.Unlock
}

// Configure is an operator-only API. Transport is responsible for authorization.
// Allowlist entries are exact canonical contact IDs, never unverified aliases.
func (s *Service) Configure(ctx context.Context, account string, config Config) error {
	s.configLock.Lock()
	defer s.configLock.Unlock()
	if strings.TrimSpace(account) == "" {
		return errors.New("conta obrigatória")
	}
	if config.Mode != Disabled && config.Mode != Test && config.Mode != Public {
		return errors.New("modo comercial inválido")
	}
	seen := map[string]bool{}
	entries := []string{}
	for _, contact := range config.Allowlist {
		contact = strings.TrimSpace(contact)
		if contact == "" {
			return errors.New("contato de teste vazio")
		}
		if !seen[contact] {
			entries = append(entries, contact)
			seen[contact] = true
		}
	}
	config.Allowlist = entries
	config.GroupPhone = onlyDigits(config.GroupPhone)
	if config.GroupPhone == "" {
		config.GroupPhone = defaultGroupPhone
	}
	if len(config.GroupPhone) < 10 || len(config.GroupPhone) > 15 {
		return errors.New("telefone do setor de grupos deve conter DDI e entre 10 e 15 dígitos")
	}
	config.FinalMessage1 = strings.TrimSpace(config.FinalMessage1)
	config.FinalMessage2 = strings.TrimSpace(config.FinalMessage2)
	config.FinalMessage3 = strings.TrimSpace(config.FinalMessage3)
	config.FinalMessage4 = strings.TrimSpace(config.FinalMessage4)
	if len([]rune(config.FinalMessage1)) > 2000 || len([]rune(config.FinalMessage2)) > 2000 || len([]rune(config.FinalMessage3)) > 2000 || len([]rune(config.FinalMessage4)) > 2000 {
		return errors.New("cada mensagem final deve ter no máximo 2000 caracteres")
	}
	previous, err := s.Configuration(ctx, account)
	if err != nil {
		return err
	}
	config.Activated = previous.Activated
	if config.Mode != Disabled && (previous.Mode != config.Mode || previous.Activated == 0) {
		now := time.Now()
		if s.BeforeActivation != nil {
			if err := s.BeforeActivation(ctx, account, now); err != nil {
				return err
			}
		}
		config.Activated = now.Unix()
	}
	config.Epoch = previous.Epoch + 1
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO commercial_config(account,config) VALUES (?,?) ON CONFLICT(account) DO UPDATE SET config=excluded.config`, account, string(data))
	return err
}

func onlyDigits(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (s *Service) Configuration(ctx context.Context, account string) (Config, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT config FROM commercial_config WHERE account=?`, account).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		// The desktop saves under the connected (Operacao) account while
		// guests are served by the Comercial account: fall back to the
		// single saved configuration instead of empty defaults.
		err = s.db.QueryRowContext(ctx, `SELECT config FROM commercial_config ORDER BY account LIMIT 1`).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return Config{Mode: Disabled, GroupPhone: defaultGroupPhone}, nil
		}
	}
	if err != nil {
		return Config{}, err
	}
	var config Config
	if err = json.Unmarshal([]byte(raw), &config); err != nil {
		return config, err
	}
	// Merge empty fields from another account's saved configuration: the
	// desktop and the guest-facing account may hold separate rows.
	if config.FinalMessage1 == "" || config.FinalMessage2 == "" || config.FinalMessage3 == "" || config.FinalMessage4 == "" || len(config.Allowlist) == 0 {
		rows, qerr := s.db.QueryContext(ctx, `SELECT config FROM commercial_config WHERE account<>?`, account)
		if qerr == nil {
			defer rows.Close()
			for rows.Next() {
				var otherRaw string
				if rows.Scan(&otherRaw) != nil {
					continue
				}
				var other Config
				if json.Unmarshal([]byte(otherRaw), &other) != nil {
					continue
				}
				if config.FinalMessage1 == "" {
					config.FinalMessage1 = other.FinalMessage1
				}
				if config.FinalMessage2 == "" {
					config.FinalMessage2 = other.FinalMessage2
				}
				if config.FinalMessage3 == "" {
					config.FinalMessage3 = other.FinalMessage3
				}
				if config.FinalMessage4 == "" {
					config.FinalMessage4 = other.FinalMessage4
				}
				if len(config.Allowlist) == 0 {
					config.Allowlist = other.Allowlist
				}
			}
		}
	}
	if config.GroupPhone == "" {
		config.GroupPhone = defaultGroupPhone
	}
	return config, nil
}
func (s *Service) load(ctx context.Context, account, contact string) (state, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT state FROM commercial_contacts WHERE account=? AND contact=?`, account, contact).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return state{}, nil
	}
	if err != nil {
		return state{}, err
	}
	var st state
	err = json.Unmarshal([]byte(raw), &st)
	return st, err
}
func (s *Service) save(ctx context.Context, in Input, st state) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO commercial_contacts(account,contact,state) VALUES (?,?,?) ON CONFLICT(account,contact) DO UPDATE SET state=excluded.state`, in.Account, in.Contact, string(data))
	if err != nil {
		return err
	}
	if in.MessageID != "" {
		_, err = tx.ExecContext(ctx, `INSERT INTO commercial_messages(account,contact,message_id) VALUES (?,?,?)`, in.Account, in.Contact, in.MessageID)
		if err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM quote_followups WHERE account=? AND contact=?`, in.Account, in.Contact); err != nil {
		return err
	}
	if !in.TestSession && in.MessageID != "" && st.QuotedAt.Equal(in.Now) && len(st.Categories) > 0 && !st.Paused && !st.AwaitingProof {
		if _, err = tx.ExecContext(ctx, `INSERT INTO quote_followups(account,contact,trigger_id,quoted) VALUES(?,?,?,?)`, in.Account, in.Contact, in.MessageID, in.Now.UnixNano()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Resume explicitly releases human ownership; elapsed time never does so.
func (s *Service) Resume(ctx context.Context, account, contact string) error {
	if err := validIdentity(account, contact); err != nil {
		return err
	}
	unlock := s.lock(account, contact)
	defer unlock()
	st, err := s.load(ctx, account, contact)
	if err != nil {
		return err
	}
	st.Paused = false
	st.Repeated = 0
	st.PreviousPrompt = ""
	st.LastPrompt = ""
	if st.QuoteActive {
		if _, err = s.runQuote(ctx, account, contact, "cancelar"); err != nil {
			return err
		}
	}
	st.QuoteActive = false
	st.Categories = nil
	st.SelectedCategory = nil
	st.AwaitingChoice = false
	st.QuotedAt = time.Time{}
	st.Plan = nil
	st.SelectedRooms = nil
	st.AwaitingProof = false
	if err := s.save(ctx, Input{Account: account, Contact: contact}, st); err != nil {
		return err
	}
	return s.SetOwner(ctx, account, contact, "")
}

// Pause hands this contact to a human without discarding the quote already collected.
func (s *Service) Pause(ctx context.Context, account, contact string) error {
	if err := validIdentity(account, contact); err != nil {
		return err
	}
	if err := s.SetOwner(ctx, account, contact, "human"); err != nil {
		return err
	}
	unlock := s.lock(account, contact)
	defer unlock()
	st, err := s.load(ctx, account, contact)
	if err != nil {
		return err
	}
	st.Paused = true
	return s.save(ctx, Input{Account: account, Contact: contact}, st)
}

func (s *Service) AwaitingPaymentProof(ctx context.Context, account, contact string) (bool, error) {
	st, err := s.load(ctx, account, contact)
	return st.AwaitingProof, err
}

// PendingPreReservation returns the completed selection without consuming it.
// It remains available after proof delivery so the Bitz attempt can be gated
// by an explicit payment confirmation from finance.
func (s *Service) PendingPreReservation(ctx context.Context, account, contact string) (*PreReservation, error) {
	st, err := s.load(ctx, account, contact)
	if err != nil || st.Plan == nil || len(st.SelectedRooms) != len(st.Plan.Rooms) {
		return nil, err
	}
	return &PreReservation{CheckIn: st.Plan.CheckIn, CheckOut: st.Plan.CheckOut, Categories: append([]omnibees.Category(nil), st.SelectedRooms...), Rooms: append([]QuoteRoom(nil), st.Plan.Rooms...)}, nil
}

func (s *Service) PaymentProofDelivered(ctx context.Context, account, contact string) error {
	unlock := s.lock(account, contact)
	defer unlock()
	st, err := s.load(ctx, account, contact)
	if err != nil {
		return err
	}
	if !st.AwaitingProof {
		return errors.New("comprovante não aguardado")
	}
	st.AwaitingProof = false
	st.Paused = true
	return s.save(ctx, Input{Account: account, Contact: contact}, st)
}

// Pipeline returns the local operational state used by the optional web control panel.
func (s *Service) Pipeline(ctx context.Context) ([]PipelineContact, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT account,contact,state FROM commercial_contacts ORDER BY contact`)
	if err != nil {
		return nil, err
	}
	items := []PipelineContact{}
	for rows.Next() {
		var item PipelineContact
		var raw string
		if err := rows.Scan(&item.Account, &item.Contact, &raw); err != nil {
			return nil, err
		}
		var st state
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			return nil, fmt.Errorf("estado comercial de %s: %w", item.Contact, err)
		}
		item.Paused, item.QuoteActive, item.AwaitingChoice = st.Paused, st.QuoteActive, st.AwaitingChoice
		if !st.LastSeen.IsZero() {
			item.LastSeen = st.LastSeen.UTC().Format(time.RFC3339)
		}
		if st.Plan != nil {
			item.CheckIn, item.CheckOut, item.Rooms = st.Plan.CheckIn, st.Plan.CheckOut, len(st.Plan.Rooms)
			for _, room := range st.Plan.Rooms {
				item.Adults += room.Adults
				item.Children += len(room.Ages)
			}
		}
		for _, category := range st.Categories {
			item.Categories = append(item.Categories, category.Name)
		}
		if st.SelectedCategory != nil {
			item.SelectedCategories = append(item.SelectedCategories, st.SelectedCategory.Name)
		}
		for _, category := range st.SelectedRooms {
			item.SelectedCategories = append(item.SelectedCategories, category.Name)
		}
		item.Stage = pipelineStage(st, "")
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range items {
		var status, code string
		e := s.db.QueryRowContext(ctx, `SELECT status,code FROM bitz_prereservations WHERE account=? AND contact=? ORDER BY updated_at DESC LIMIT 1`, items[i].Account, items[i].Contact).Scan(&status, &code)
		if e != nil && !errors.Is(e, sql.ErrNoRows) && !strings.Contains(e.Error(), "no such table") {
			return nil, e
		}
		items[i].PreReservationStatus, items[i].PreReservationCode = status, code
		if status != "" {
			items[i].Stage = pipelineStage(state{}, status)
		}
	}
	return items, nil
}

func pipelineStage(st state, jobStatus string) string {
	switch jobStatus {
	case "approved":
		return "approved"
	case "awaiting_approval":
		return "awaiting_approval"
	case "awaiting_payment_confirmation":
		return "pre_reservation"
	case "running", "failed", "manual_review":
		return "pre_reservation"
	}
	if st.Paused {
		return "human"
	}
	if st.SelectedCategory != nil || len(st.SelectedRooms) > 0 {
		return "suite_selected"
	}
	if len(st.Categories) > 0 || st.Plan != nil {
		return "quote_sent"
	}
	if st.QuoteActive {
		return "collecting"
	}
	return "new"
}

// Reset removes an isolated conversation state so its next message starts at
// the greeting. Transport uses this when an operator starts or exits a test.
func (s *Service) Reset(ctx context.Context, account, contact string) error {
	if err := validIdentity(account, contact); err != nil {
		return err
	}
	unlock := s.lock(account, contact)
	defer unlock()
	st, err := s.load(ctx, account, contact)
	if err != nil {
		return err
	}
	if st.QuoteActive {
		if _, err = s.runQuote(ctx, account, contact, "cancelar"); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM commercial_contacts WHERE account=? AND contact=?`, account, contact)
	return err
}

func (s *Service) Handle(ctx context.Context, in Input) (result Reply, failure error) {
	if err := validIdentity(in.Account, in.Contact); err != nil {
		return Reply{}, err
	}
	if in.MessageID == "" {
		return Reply{}, errors.New("ID de mensagem obrigatório")
	}
	if in.Now.IsZero() {
		in.Now = time.Now()
	}
	unlock := s.lock(in.Account, in.Contact)
	defer unlock()
	config, err := s.Configuration(ctx, in.Account)
	if err != nil {
		return Reply{}, err
	}
	// Test mode is an operator-only simulation. Merely being present in an
	// allowlist must never turn arbitrary WhatsApp messages into AI traffic.
	allowed := config.Mode == Public || (config.Mode == Test && in.TestSession)
	if !allowed {
		return Reply{}, nil
	}
	var exists int
	err = s.db.QueryRowContext(ctx, `SELECT 1 FROM commercial_messages WHERE account=? AND contact=? AND message_id=?`, in.Account, in.Contact, in.MessageID).Scan(&exists)
	if err == nil {
		return Reply{Handled: true}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Reply{}, err
	}
	st, err := s.load(ctx, in.Account, in.Contact)
	if err != nil {
		return Reply{}, err
	}
	if st.Paused {
		return Reply{Handled: true}, s.save(ctx, in, st)
	}
	// The contact lock stays held until a failed turn has been persisted.
	defer func() {
		if recover() != nil || (failure != nil && ctx.Err() == nil) {
			result, failure = s.escalate(ctx, in, st, "Falha ao processar o atendimento.")
		}
	}()
	lastSeen := st.LastSeen
	idle := st.LastSeen.IsZero() || in.Now.Sub(st.LastSeen) >= 24*time.Hour
	if in.Now.After(st.LastSeen) {
		st.LastSeen = in.Now
	}
	text := strings.ToLower(strings.TrimSpace(in.Text))
	if !st.Paused && !st.AwaitingProof && (idle || st.AwaitingChoice || st.QuoteActive || WantsCorrection(in.Text)) {
		in.Text = RelativeStayDates(in.Text, in.Now)
	}
	guestMessage := in.Text
	salutation := !in.Audio && !st.Paused && greetingOnly(text)
	if salutation && !idle && st.ConfigEpoch == config.Epoch {
		r := Reply{Handled: true}
		if in.Now.Sub(lastSeen) > 2*time.Minute {
			if st.AwaitingChoice {
				r.Text = welcome
			} else if st.QuoteActive {
				r.Text = st.LastPrompt
			}
		}
		return r, s.save(ctx, in, st)
	}
	normalizedGuest := utils.Normalize(guestMessage)
	if !in.Audio && existingBooking.MatchString(normalizedGuest) && !noBooking.MatchString(normalizedGuest) {
		reason := "Hóspede com reserva existente. Conferir a solicitação na conversa."
		reply := "Vou chamar a equipe de reservas para verificar sua solicitação sobre a reserva que você já tem."
		if petInquiry.MatchString(normalizedGuest) {
			reason = "Reserva existente. Verificar a política de hospedagem com pet."
			reply = "Vou chamar a equipe para confirmar se você pode levar seu pet na reserva que já fez."
		}
		r, err := s.escalate(ctx, in, st, reason+"\n"+handoffSummary(st))
		r.Text = reply
		return r, err
	}
	if !in.Audio && adjacentRequest.MatchString(normalizedGuest) {
		r, err := s.escalate(ctx, in, st, "Verificar possibilidade de quartos próximos.\n"+handoffSummary(st))
		r.Text = "A equipe precisa conferir se os quartos podem ficar próximos. Vou encaminhar seu pedido."
		return r, err
	}
	if !in.Audio && accessRequest.MatchString(normalizedGuest) {
		r, err := s.escalate(ctx, in, st, "Verificar andar, acesso e adaptações solicitadas antes da reserva.\n"+handoffSummary(st))
		r.Text = "A consulta não confirma se há suíte no térreo nem as condições de acesso à suíte. Vou chamar a equipe de reservas para verificar isso com você."
		return r, err
	}
	human := !in.Audio && (WantsHuman(text) || ((idle || st.AwaitingChoice) && text == "2"))
	if human {
		text = "atendente"
		in.Text = text
	}
	if !human && !in.Audio {
		if hotelpolicy.Override(guestMessage) || len([]rune(guestMessage)) > 8000 {
			return s.escalate(ctx, in, st, "Pedido fora das regras de atendimento.")
		}
		if answer := hotelpolicy.Answer(guestMessage); answer != "" {
			if st.QuoteActive && st.LastPrompt != "" {
				answer += "\n\n" + st.LastPrompt
			}
			if idle {
				st = state{ConfigEpoch: config.Epoch, LastSeen: in.Now, AwaitingChoice: true}
			}
			return Reply{Handled: true, Text: answer}, s.save(ctx, in, st)
		}
	}
	if !salutation && !human && !st.Paused && !in.Audio && !st.AwaitingProof && !WantsCorrection(text) && !strings.HasPrefix(text, "orçamento") && (!idle || st.LastPrompt == "") {
		if st.Plan != nil && !idle && in.Now.Sub(st.QuotedAt) < 24*time.Hour && len(st.SelectedRooms) < len(st.Plan.Rooms) {
			if reply, reason := roomPreference(guestMessage, st.Plan.Rooms[len(st.SelectedRooms)]); reply != "" {
				if reason != "" {
					r, err := s.escalate(ctx, in, st, reason+"\n"+handoffSummary(st))
					r.Text = reply
					return r, err
				}
				if st.PreviousPrompt == reply {
					return s.escalate(ctx, in, st, "Preferência de acomodação não resolvida.\n"+handoffSummary(st))
				}
				st.PreviousPrompt = reply
				return Reply{Handled: true, Text: reply}, s.save(ctx, in, st)
			}
		}
		if answer := s.learned(ctx, in.Account, guestMessage, s.trackedAssistant(in.Account, in.Contact)); answer != "" {
			if st.QuoteActive && st.LastPrompt != "" {
				answer += "\n\n" + st.LastPrompt
			}
			if idle {
				st = state{LastSeen: in.Now, ConfigEpoch: config.Epoch, AwaitingChoice: true}
				answer += "\n\n" + menu
			}
			return Reply{Handled: true, Text: answer}, s.save(ctx, in, st)
		}
	}
	if !in.Audio && !human && petInquiry.MatchString(normalizedGuest) {
		r, err := s.escalate(ctx, in, st, "Confirmar condições de hospedagem com pet.\n"+handoffSummary(st))
		r.Text = "Vou chamar a equipe para confirmar as condições de hospedagem com pet."
		return r, err
	}
	if !idle && !st.Paused && !in.Audio && !st.AwaitingProof && (st.QuoteActive || st.Plan != nil) {
		currentPlan := st.Plan
		if in.Now.Sub(st.QuotedAt) >= 24*time.Hour {
			currentPlan = nil
		}
		if answer := guestQuestion(guestMessage, currentPlan, len(st.SelectedRooms)); answer != "" {
			if st.QuoteActive && st.LastPrompt != "" {
				answer += "\n\n" + st.LastPrompt
			}
			return Reply{Handled: true, Text: answer}, s.save(ctx, in, st)
		}
	}
	editing := !idle && !st.Paused && !st.AwaitingProof && st.Plan != nil && WantsCorrection(guestMessage)
	assist := s.trackedAssistant(in.Account, in.Contact)
	dateRequest := (idle || (st.AwaitingChoice && !st.QuoteActive)) && !human && directQuote(guestMessage)
	if !salutation && !human && !dateRequest && !editing && !idle && !st.Paused && !in.Audio && assist != nil {
		if st.AwaitingChoice {
			if text != "1" && text != "2" && text != "sair" && text != "cancelar" {
				in.Text = NormalizeDialogue(ctx, assist, DialogueRequest{Step: "TRIAGE", Message: in.Text, Options: []string{"orçamento", "atendente"}})
			}
		}
		text = strings.ToLower(strings.TrimSpace(in.Text))
	}
	exact := false
	r := Reply{Handled: true}
	applyQuote := func(q QuoteReply) {
		if q.Progress {
			st.PreviousPrompt = ""
			st.Repeated = 0
		}
		exact = q.Exact || q.DatePrompt
		st.SelectedRooms = nil
		st.SelectedCategory = nil
		st.AwaitingProof = false
		st.QuoteActive = q.Active
		st.LastPrompt = ""
		if q.Active {
			st.LastPrompt = q.Text
		}
		if q.Handoff {
			if q.Exact {
				r.HandoffSummary = "Confira a ocupação e as condições do orçamento antes de informar valores."
			}
			st.Paused = true
			r.Handoff = true
		}
		st.Categories = q.Categories
		st.Plan = q.Plan
		r.Text = q.Text
		r.Messages = append(r.Messages, q.Messages...)
		r.GroupRequest = q.GroupRequest
		r.Categories = q.Categories
		if q.Plan != nil && len(q.Plan.Rooms) > 0 {
			st.QuotedAt = in.Now
			r.SelectionPrompt = roomCategorySelectionPrompt(1, len(q.Plan.Rooms), q.Plan.Rooms[0].Categories)
		} else if len(q.Categories) > 0 {
			st.QuotedAt = in.Now
			r.SelectionPrompt = categorySelectionPrompt(q.Categories)
		}
		if len(q.Categories) > 0 {
			for _, msg := range []string{config.FinalMessage1, config.FinalMessage2} {
				if strings.TrimSpace(msg) != "" {
					r.AfterCatalog = append(r.AfterCatalog, msg)
				}
			}
		}
	}
	finish := func() (Reply, error) {
		if (st.QuoteActive || st.AwaitingChoice || len(st.Categories) > 0) && !st.AwaitingProof && !r.Handoff && r.Text != "" && !idle && !salutation && st.PreviousPrompt == r.Text {
			st.Repeated++
			if st.Repeated >= 2 {
				return s.escalate(ctx, in, st, "A mesma pergunta se repetiu sem avanço.")
			}
		} else {
			st.Repeated = 0
		}
		st.PreviousPrompt = r.Text
		if r.Handoff && r.HandoffSummary == "" {
			r.HandoffSummary = handoffSummary(st)
		}
		if err := s.save(ctx, in, st); err != nil {
			return Reply{}, err
		}
		if exact || strings.HasSuffix(r.Text, menu) {
			return r, nil
		}
		r.Text = HumanizeDialogue(ctx, assist, guestMessage, r.Text)
		if r.SelectionPrompt != "" {
			r.SelectionPrompt = HumanizeDialogue(ctx, assist, guestMessage, r.SelectionPrompt)
		}
		return r, nil
	}
	if in.Audio {
		if st.QuoteActive {
			if _, err = s.runQuote(ctx, in.Account, in.Contact, "cancelar"); err != nil {
				return Reply{}, err
			}
		}
		st.Paused = true
		st.QuoteActive = false
		st.AwaitingChoice = false
		st.Categories = nil
		st.SelectedCategory = nil
		st.Plan = nil
		st.SelectedRooms = nil
		st.AwaitingProof = false
		r.Handoff = true
		r.Text = "Recebi seu áudio. Para que sua mensagem seja atendida com atenção, encaminhei a conversa diretamente para nossa equipe. Um atendente responderá por aqui assim que possível."
		return finish()
	}
	if text == "sair" {
		if st.QuoteActive {
			if _, err = s.runQuote(ctx, in.Account, in.Contact, "cancelar"); err != nil {
				return Reply{}, err
			}
		}
		st = state{ConfigEpoch: config.Epoch}
		r.Text = "Atendimento encerrado. Quando precisar, é só enviar uma nova mensagem."
		return finish()
	}
	if idle || st.ConfigEpoch != config.Epoch {
		if st.QuoteActive {
			if _, err = s.runQuote(ctx, in.Account, in.Contact, "cancelar"); err != nil {
				return Reply{}, err
			}
		}
		st.QuoteActive = false
		st.Categories = nil
		st.SelectedCategory = nil
		st.AwaitingChoice = true
		st.Plan = nil
		st.SelectedRooms = nil
		st.AwaitingProof = false
	}
	st.ConfigEpoch = config.Epoch
	if salutation {
		r.Text = welcome
		exact = true
		return finish()
	}
	explicitBudget := text == "orçamento" || text == "orcamento" || strings.HasPrefix(text, "orçamento ") || strings.HasPrefix(text, "orcamento ")
	if dateRequest {
		explicitBudget = true
	}
	if idle && !explicitBudget && !human && text != "1" {
		r.Text = welcome
		exact = true
		return finish()
	}
	menuBudget := text == "1"
	budgetChoice := explicitBudget || menuBudget
	if st.AwaitingChoice && !budgetChoice && !human {
		exact = true
		r.Text = "Pode começar pelas datas de *entrada* e *saída*. Quando você pretende se hospedar?"
		return finish()
	} else if text == "atendimento humano" || text == "atendente" || text == "humano" || text == "falar com atendente" || text == "falar com um atendente" || text == "outros assuntos" || (!st.QuoteActive && len(st.Categories) == 0 && text == "2") {
		if st.QuoteActive {
			if _, err = s.runQuote(ctx, in.Account, in.Contact, "cancelar"); err != nil {
				return Reply{}, err
			}
		}
		st.Paused = true
		st.QuoteActive = false
		st.AwaitingChoice = false
		r.Handoff = true
		r.Text = "Tudo certo. Encaminhei sua conversa para nossa equipe e pausei o atendimento automático. Um atendente responderá por aqui assim que possível."
	} else if explicitBudget || (menuBudget && !st.QuoteActive && len(st.Categories) == 0) {
		st.AwaitingChoice = false
		q, e := s.runQuote(ctx, in.Account, in.Contact, "orçamento")
		if e != nil {
			return Reply{}, e
		}
		// A natural first request can already contain several explicit fields.
		// Reuse it for each consecutive quote step and stop at the first field
		// that was not stated, so the guest is not asked to repeat information.
		if explicitBudget && !strings.EqualFold(strings.TrimSpace(guestMessage), "orçamento") && !strings.EqualFold(strings.TrimSpace(guestMessage), "orcamento") {
			var fed bool
			if q.DatePrompt {
				dates, _ := StayInput(guestMessage)
				if hasDatePair(guestMessage) || len(dates) > 0 || hasGuestDetails(guestMessage) || strings.Contains(strings.ToLower(guestMessage), "casal") {
					q, e = s.runQuote(ctx, in.Account, in.Contact, guestMessage)
					fed = true
				}
			} else {
				q, fed, e = s.prefillOneShot(ctx, in.Account, in.Contact, guestMessage, q)
			}
			if e == nil && q.Active && !fed {
				q, e = s.prefillQuote(ctx, in.Account, in.Contact, guestMessage, assist, q)
			}
			if e != nil {
				return Reply{}, e
			}
		}
		applyQuote(q)
	} else if text == "cancelar" || text == "menu" {
		if st.QuoteActive {
			if _, e := s.runQuote(ctx, in.Account, in.Contact, "cancelar"); e != nil {
				return Reply{}, e
			}
		}
		st.QuoteActive = false
		st.Categories = nil
		st.AwaitingProof = false
		r.Text = menu
	} else if st.QuoteActive || (editing && st.Plan != nil) {
		q, e := s.runQuote(ctx, in.Account, in.Contact, in.Text)
		if e != nil {
			return Reply{}, e
		}
		applyQuote(q)
	} else if st.AwaitingProof {
		// Media without a supported proof must not repeat the payment instruction.
		if strings.TrimSpace(in.Text) != "" {
			r.Text = config.FinalMessage3
		}
	} else if st.Plan != nil && len(st.Plan.Rooms) > 0 {
		if in.Now.Sub(st.QuotedAt) >= 24*time.Hour {
			st.Categories, st.Plan, st.SelectedRooms = nil, nil, nil
			st.AwaitingProof = false
			r.Text = "Este orçamento expirou. Envie orçamento para consultar valores atualizados."
		} else {
			roomIndex := len(st.SelectedRooms)
			if roomIndex >= len(st.Plan.Rooms) {
				st.Plan, st.SelectedRooms = nil, nil
				r.Text = menu
			} else {
				roomCategories := st.Plan.Rooms[roomIndex].Categories
				for i, c := range roomCategories {
					if text == strconv.Itoa(i+1) || text == strings.ToLower(c.Key) || text == strings.ToLower(c.Name) {
						st.SelectedRooms = append(st.SelectedRooms, c)
						break
					}
				}
				if len(st.SelectedRooms) == roomIndex {
					r.Text = roomCategorySelectionPrompt(roomIndex+1, len(st.Plan.Rooms), roomCategories)
				} else if len(st.SelectedRooms) < len(st.Plan.Rooms) {
					next := len(st.SelectedRooms)
					r.Text = "Categoria do quarto confirmada.\n\n" + roomCategorySelectionPrompt(next+1, len(st.Plan.Rooms), st.Plan.Rooms[next].Categories)
				} else {
					r.Text = "Categoria escolhida."
					r.AfterSelection = config.FinalMessage3
					st.AwaitingProof = true
				}
			}
		}
	} else if len(st.Categories) > 0 {
		if in.Now.Sub(st.QuotedAt) >= 24*time.Hour {
			st.Categories = nil
			st.AwaitingProof = false
			r.Text = "Este orçamento expirou. Envie orçamento para consultar valores atualizados."
		} else {
			for i, c := range st.Categories {
				if text == strconv.Itoa(i+1) || text == strings.ToLower(c.Key) || text == strings.ToLower(c.Name) {
					selected := c
					r.SelectedCategory = &selected
					st.SelectedCategory = &selected
					st.AwaitingProof = true
					r.Text = "Categoria escolhida."
					r.AfterSelection = config.FinalMessage3
					break
				}
			}
			if r.SelectedCategory == nil {
				r.Text = categorySelectionPrompt(st.Categories)
			}
		}
	} else {
		r.Text = menu
	}
	return finish()
}

func (s *Service) prefillQuote(ctx context.Context, account, contact, message string, assist AssistantFunc, current QuoteReply) (QuoteReply, error) {
	if assist == nil || !current.Active {
		return current, nil
	}
	steps := []string{
		"PUBLIC_QUOTE_CHECKIN",
		"PUBLIC_QUOTE_CHECKOUT",
		"PUBLIC_QUOTE_ROOMS",
		"PUBLIC_QUOTE_ROOM_ADULTS",
		"PUBLIC_QUOTE_ROOM_CHILDREN",
		"PUBLIC_QUOTE_ROOM_AGES",
	}
	for _, step := range steps {
		value := NormalizeDialogue(ctx, assist, DialogueRequest{
			Step:    step,
			Message: message,
			Prompt:  "Extraia somente o dado explicitamente informado para " + step + ". A mensagem pode conter outros dados da hospedagem.",
		})
		if strings.TrimSpace(value) == strings.TrimSpace(message) || value == "atendente" || value == "sair" {
			break
		}
		next, err := s.runQuote(ctx, account, contact, value)
		if err != nil {
			return current, err
		}
		current = next
		if !current.Active || current.Exact {
			break
		}
	}
	return current, nil
}

func roomCategorySelectionPrompt(current, total int, categories []omnibees.Category) string {
	return fmt.Sprintf("*Quarto %d de %d*\n%s", current, total, categorySelectionPrompt(categories))
}

func categorySelectionPrompt(categories []omnibees.Category) string {
	var b strings.Builder
	b.WriteString("Escolha uma categoria pelo número:\n")
	for i, category := range categories {
		fmt.Fprintf(&b, "%d — %s — %s\n", i+1, category.Name, formatBRL(category.TotalCents))
		if category.AvailabilityNotice != "" {
			fmt.Fprintf(&b, "   ⚠️ %s\n", category.AvailabilityNotice)
		}
	}
	b.WriteString("\nSe precisar mudar os dados, envie *corrigir*. Ou envie *atendente* para falar com nossa equipe. Para encerrar, envie *sair*.")
	return b.String()
}

func formatBRL(cents int64) string {
	whole := strconv.FormatInt(cents/100, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	return fmt.Sprintf("R$ %s,%02d", whole, cents%100)
}

var (
	oneShotDateRE     = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})/(\d{4})\b`)
	oneShotAdultsRE   = regexp.MustCompile(`(?i)(\d+)\s*adultos?`)
	oneShotChildrenRE = regexp.MustCompile(`(?i)(\d+)\s*crian[çc]as?`)
	oneShotRoomsRE    = regexp.MustCompile(`(?i)(\d+)\s*quartos?`)
	oneShotAgesRE     = regexp.MustCompile(`(?i)(\d{1,2})\s*anos?`)
)

// prefillOneShot parses "orçamento 2 adultos 1 criança 09 anos 30/12/2026 a
// 04/01/2027" deterministically and feeds each quote step in order, stopping
// at the first field that was not stated.
func (s *Service) prefillOneShot(ctx context.Context, account, contact, message string, current QuoteReply) (QuoteReply, bool, error) {
	if !current.Active {
		return current, false, nil
	}
	dates := oneShotDateRE.FindAllStringSubmatch(message, -1)
	if len(dates) < 2 {
		return current, false, nil
	}
	format := func(d []string) string {
		day, _ := strconv.Atoi(d[1])
		month, _ := strconv.Atoi(d[2])
		return fmt.Sprintf("%02d/%02d/%s", day, month, d[3])
	}
	if oneShotAdultsRE.FindStringSubmatch(message) == nil && !oneShotRoomsRE.MatchString(message) {
		next, err := s.runQuote(ctx, account, contact, message)
		return next, true, err
	}
	steps := []string{format(dates[0]), format(dates[1])}
	rooms := "1"
	if m := oneShotRoomsRE.FindStringSubmatch(message); m != nil {
		rooms = m[1]
	}
	steps = append(steps, rooms)
	if rooms != "1" {
		for _, step := range steps {
			next, err := s.runQuote(ctx, account, contact, step)
			if err != nil || !next.Active || next.Exact {
				return next, true, err
			}
			current = next
		}
		return current, true, nil
	}
	adults := oneShotAdultsRE.FindStringSubmatch(message)
	if adults == nil {
		return current, false, nil
	}
	steps = append(steps, adults[1])
	children := "0"
	if m := oneShotChildrenRE.FindStringSubmatch(message); m != nil {
		children = m[1]
	}
	steps = append(steps, children)
	if children != "0" {
		ages := oneShotAgesRE.FindAllStringSubmatch(message, -1)
		if len(ages) > 0 {
			parts := make([]string, len(ages))
			for i, age := range ages {
				parts[i] = age[1]
			}
			steps = append(steps, strings.Join(parts, ","))
		}
	}
	for _, step := range steps {
		next, err := s.runQuote(ctx, account, contact, step)
		if err != nil {
			return current, true, err
		}
		current = next
		if !current.Active || current.Exact {
			break
		}
	}
	return current, true, nil
}

// handoffSummary tells the human where the conversation stopped, so they do
// not need to reread it. Built only from state the bot already holds.
func handoffSummary(st state) string {
	var b strings.Builder
	if st.Plan != nil {
		fmt.Fprintf(&b, "Orçamento: %s a %s", st.Plan.CheckIn, st.Plan.CheckOut)
		adults, children := 0, 0
		for _, room := range st.Plan.Rooms {
			adults += room.Adults
			children += len(room.Ages)
		}
		fmt.Fprintf(&b, ", %d quarto(s), %d adulto(s)", len(st.Plan.Rooms), adults)
		if children > 0 {
			fmt.Fprintf(&b, ", %d criança(s)", children)
		}
		b.WriteString("\n")
	}
	if len(st.Categories) > 0 {
		names := make([]string, len(st.Categories))
		for i, c := range st.Categories {
			names[i] = c.Name
		}
		b.WriteString("Categorias enviadas: " + strings.Join(names, ", ") + "\n")
	}
	if st.SelectedCategory != nil {
		b.WriteString("Categoria escolhida: " + st.SelectedCategory.Name + "\n")
	}
	if st.AwaitingProof {
		b.WriteString("Aguardando comprovante de pagamento.\n")
	}
	return strings.TrimSpace(b.String())
}

// Funnel counts contacts per pipeline stage, for the operator command.
func (s *Service) Funnel(ctx context.Context) (map[string]int, int, error) {
	items, err := s.Pipeline(ctx)
	if err != nil {
		return nil, 0, err
	}
	counts := map[string]int{}
	for _, item := range items {
		counts[item.Stage]++
	}
	return counts, len(items), nil
}

// No guest-controlled message or model output is forwarded as an instruction.
func (s *Service) escalate(ctx context.Context, in Input, st state, reason string) (Reply, error) {
	st.Paused = true
	st.LastSeen = in.Now
	st.AwaitingProof = false
	st.AwaitingChoice = false
	st.Categories = nil
	st.Plan = nil
	st.SelectedRooms = nil
	st.SelectedCategory = nil
	st.LastPrompt = ""
	r := Reply{Handled: true, Handoff: true, Text: "Vou chamar a equipe de reservas para conferir os detalhes e continuar seu atendimento por aqui.", HandoffSummary: reason}
	if err := s.save(ctx, in, st); err != nil {
		return Reply{}, err
	}
	return r, nil
}

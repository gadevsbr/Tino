package whatsapp

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/gadevsbr/tino/internal/accounts"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/chat"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// One per desktop account. Rebuilding the hotel runtime does not reconnect WhatsApp.
type Protection struct {
	Store     *chat.Store
	ID        string
	Online    atomic.Int64
	Importing atomic.Int32
	Failed    atomic.Bool
	Pairing   atomic.Bool
}

func (p *Protection) Ready() bool {
	return p.Online.Load() > 0 && p.Importing.Load() == 0 && !p.Failed.Load() && !p.Pairing.Load()
}

func (s *Service) identity(ctx context.Context, jid types.JID) string {
	if !individualJID(jid) {
		return ""
	}
	if pn := s.resolvePhone(ctx, jid, types.EmptyJID); pn != "" {
		return pn
	}
	return jid.ToNonAD().String()
}

func (s *Service) SetHuman(ctx context.Context, jid types.JID, human bool) error {
	account, contact := s.accountJID(), s.identity(ctx, jid)
	if account == "" || contact == "" {
		return errors.New("conta ou conversa indisponível")
	}
	if human {
		return s.commercial.SetOwner(ctx, account, contact, "human")
	}
	if s.guard != nil && !s.guard.Ready() {
		return errors.New("aguarde a sincronização antes de liberar a IA")
	}
	return s.commercial.Resume(ctx, account, contact)
}

func (s *Service) StatusFor(ctx context.Context, jid types.JID) string {
	if s.guard != nil && s.guard.Failed.Load() {
		return "Proteção indisponível · IA pausada"
	}
	if s.guard == nil || !s.guard.Ready() {
		return "Sincronizando"
	}
	key := s.identity(ctx, jid)
	if key == "" {
		return ""
	}
	status, err := s.commercial.GuestStatus(ctx, s.accountJID(), key)
	if err != nil {
		return "Indisponível"
	}
	switch status {
	case "human":
		return "Atendimento humano"
	case "waiting":
		return "Aguardando recepção"
	case "history", "pending", "recent":
		return "Protegido por histórico"
	}
	if status != "ai" {
		return "Sem atendimento ativo"
	}
	cfg, e := s.commercial.Configuration(ctx, s.accountJID())
	if e == nil && cfg.Mode == commercial.Public && status == "ai" && s.can(accounts.CapGuestService) {
		return "IA atendendo"
	}
	return "Sem atendimento ativo"
}

type Counts struct{ Today, Recent, Pending int }

func (s *Service) Snapshot(ctx context.Context, at time.Time, apply bool) (Counts, error) {
	return s.snapshot(ctx, at, apply, false)
}
func (s *Service) snapshot(ctx context.Context, at time.Time, apply, reconnect bool) (Counts, error) {
	var n Counts
	if s.guard == nil {
		return n, nil
	}
	local := at.In(s.cfg.Timezone)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.cfg.Timezone).Unix()
	since := at.Add(-24 * time.Hour).Unix()
	rows, err := s.guard.Store.ProtectionHistory(ctx, s.guard.ID, since)
	if err != nil {
		return n, err
	}
	for _, row := range rows {
		jid, e := types.ParseJID(row.JID)
		if e != nil || !individualJID(jid) {
			continue
		}
		reason := ""
		switch {
		case row.Pending:
			n.Pending++
			reason = "pending"
		case row.Last >= today:
			n.Today++
			reason = "history"
		case row.Outgoing >= since:
			n.Recent++
			reason = "recent"
		default:
			continue
		}
		if apply {
			stamp := at
			if reconnect {
				stamp = time.Unix(row.Last, 0)
			}
			if err := s.commercial.ProtectHistory(ctx, s.accountJID(), s.identity(ctx, jid), reason, stamp); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}

func (s *Service) Activate(ctx context.Context, account string, at time.Time) error {
	if s.accountJID() != account {
		return nil
	}
	_, err := s.Snapshot(ctx, at, true)
	return err
}

func (s *Service) syncProtection(raw any) {
	p := s.guard
	if p == nil {
		return
	}
	switch evt := raw.(type) {
	case *events.Disconnected, *events.LoggedOut, *events.OfflineSyncPreview:
		p.Online.Store(0)
	case *events.PairSuccess:
		p.Pairing.Store(true)
	case *events.HistorySync:
		if evt.Data == nil {
			return
		}
		// New history can arrive after the offline queue. Protect late imports too.
		p.Importing.Add(1)
		defer p.Importing.Add(-1)
		s.importProtection(evt)
		if evt.Data.GetSyncType().String() == "RECENT" && (evt.Data.Progress == nil || evt.Data.GetProgress() >= 100) {
			p.Pairing.Store(false)
		}
	case *events.OfflineSyncCompleted:
		p.Online.Store(0)
		ctx := context.Background()
		account := s.accountJID()
		cfg, err := s.commercial.Configuration(ctx, account)
		if account == "" || err != nil {
			return
		}
		if cfg.Mode == commercial.Public && cfg.Activated == 0 {
			if s.commercial.Configure(ctx, account, cfg) != nil {
				return
			}
		}
		if _, err = s.snapshot(ctx, time.Now(), cfg.Mode == commercial.Public, true); err != nil {
			return
		}
		p.Online.Store(time.Now().Unix())
	}
}

func (s *Service) importProtection(evt *events.HistorySync) {
	ctx := context.Background()
	now := time.Now()
	for _, c := range evt.Data.GetConversations() {
		jid, err := types.ParseJID(c.GetID())
		if err != nil || !individualJID(jid) {
			continue
		}
		last := int64(c.GetConversationTimestamp())
		for _, m := range c.GetMessages() {
			last = max(last, int64(m.GetMessage().GetMessageTimestamp()))
		}
		if c.GetUnreadCount() == 0 && last < now.Add(-24*time.Hour).Unix() {
			continue
		}
		if err := s.commercial.ProtectHistory(ctx, s.accountJID(), s.identity(ctx, jid), "history", time.Unix(last, 0)); err != nil {
			s.guard.Failed.Store(true)
		}
	}
}

type guestCheck struct{}

func (s *Service) protectGuest(ctx context.Context, account, contact string, at time.Time) (context.Context, bool) {
	p := s.guard
	if p == nil {
		return ctx, true
	}
	cfg, err := s.commercial.Configuration(ctx, account)
	if err != nil {
		return ctx, false
	}
	online := p.Online.Load()
	if cfg.Mode != commercial.Public {
		return ctx, false
	}
	if !p.Ready() || cfg.Activated == 0 || at.Unix() <= max(online, cfg.Activated) {
		if !at.IsZero() && at.After(time.Now().Add(-24*time.Hour)) {
			if err := s.commercial.ProtectHistory(ctx, account, contact, "history", at); err != nil {
				p.Failed.Store(true)
			}
		}
		return ctx, false
	}
	reason, rev, err := s.commercial.Owner(ctx, account, contact)
	if err != nil || reason != "" || at.Unix() <= rev/int64(time.Second) {
		return ctx, false
	}
	status, err := s.commercial.GuestStatus(ctx, account, contact)
	if err != nil || status == "waiting" {
		return ctx, false
	}
	// Recheck before dequeuing and before each outbound message, including catalog items.
	check := func() bool {
		if !p.Ready() || p.Online.Load() != online || s.accountJID() != account || !s.account().Enabled || !s.can(accounts.CapGuestService) {
			return false
		}
		current, e := s.commercial.Configuration(ctx, account)
		if e != nil || current.Epoch != cfg.Epoch || current.Mode != commercial.Public {
			return false
		}
		owner, v, e := s.commercial.Owner(ctx, account, contact)
		return e == nil && owner == "" && v == rev
	}
	return context.WithValue(ctx, guestCheck{}, check), true
}

func allowedSend(ctx context.Context) bool {
	check, ok := ctx.Value(guestCheck{}).(func() bool)
	return !ok || check()
}

func (s *Service) manualCandidate(evt *events.Message) bool {
	if s.guard == nil || evt == nil || evt.Message == nil || !evt.Info.IsFromMe || !individualJID(evt.Info.Chat) {
		return false
	}
	if isSelfChat(s.client.Store.ID, s.client.Store.LID, evt.Info.Chat, true) {
		return false
	}
	m := evt.Message
	if m.GetProtocolMessage() != nil {
		return false
	}
	return m.GetSenderKeyDistributionMessage() == nil || m.GetConversation() != "" || m.GetExtendedTextMessage() != nil || m.GetImageMessage() != nil || m.GetAudioMessage() != nil || m.GetDocumentMessage() != nil || m.GetVideoMessage() != nil
}

// Learning is opt-in and excludes operators, self chats and unresolved identities.
func (s *Service) CanLearn(ctx context.Context, jid types.JID) bool {
	if !individualJID(jid) || isSelfChat(s.client.Store.ID, s.client.Store.LID, jid, true) {
		return false
	}
	phone := s.resolvePhone(ctx, jid, types.EmptyJID)
	return phone != "" && s.client.Store.ID != nil && phone != s.client.Store.ID.User && !s.auth.Allowed(phone)
}

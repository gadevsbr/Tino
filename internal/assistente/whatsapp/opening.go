package whatsapp

import (
	"context"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"go.mau.fi/whatsmeow/types"
)

type openingWaited struct{}
type openingBatch struct {
	ctx      context.Context
	parts    []string
	deadline time.Time
	timer    *time.Timer
}

// All operations for a key, including expiration, run on the same transport
// FIFO. An expired timer must not send a newer batch or revive a paused chat.
func (s *Service) collectOpening(ctx context.Context, key, body string, quiet, limit time.Duration, send func(context.Context, string)) {
	batch := &openingBatch{ctx: ctx, deadline: time.Now().Add(limit)}
	if prev, ok := s.openings.Load(key); ok {
		old := prev.(*openingBatch)
		old.timer.Stop()
		if allowedSend(old.ctx) {
			batch.parts = old.parts
			batch.deadline = old.deadline
		}
	}
	batch.parts = append(batch.parts, body)
	s.openings.Store(key, batch)
	batch.timer = time.AfterFunc(min(quiet, time.Until(batch.deadline)), func() {
		s.queue.Enqueue(key, func() {
			if !s.openings.CompareAndDelete(key, batch) || !allowedSend(batch.ctx) || batch.ctx.Err() != nil {
				return
			}
			send(context.WithValue(batch.ctx, openingWaited{}, true), commercial.JoinOpening(batch.parts))
		})
	})
}
func (s *Service) bufferGuest(ctx context.Context, key, account, contact, id, body string, chat types.JID, media bool) bool {
	t := strings.ToLower(strings.TrimSpace(body))
	if !media && t == "" {
		return false
	}
	if media || t == "sair" || t == "cancelar" || t == "menu" || commercial.WantsHuman(body) || t == "2" {
		if prev, ok := s.openings.LoadAndDelete(key); ok {
			prev.(*openingBatch).timer.Stop()
		}
		return false
	}
	if s.commercial == nil || !s.commercial.Opening(ctx, account, contact) {
		return false
	}
	s.collectOpening(ctx, key, body, 5*time.Second, 12*time.Second, func(c context.Context, combined string) {
		s.handleGuest(c, account, contact, id, combined, chat, false)
	})
	return true
}

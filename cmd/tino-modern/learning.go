package main

import (
	"context"
	"errors"
	"github.com/gadevsbr/tino/internal/chat"
	"os/user"
	"slices"
	"sort"
	"time"

	"github.com/gadevsbr/tino/internal/accounts"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"go.mau.fi/whatsmeow/types"
)

type LearnContact struct{ JID, Name string }
type LearningPage struct {
	Account  string
	Config   commercial.LearningSettings
	Contacts []LearnContact
	Items    []commercial.Lesson
	Actions  []commercial.LearningAction
}

func (a *App) learningAccount() (string, error) {
	m := a.mgrs[accounts.Comercial]
	if m == nil || m.Client.Store.ID == nil {
		return "", errors.New("conecte a conta Comercial para acessar a central")
	}
	return m.Client.Store.ID.ToNonAD().String(), nil
}
func (a *App) LearningData() (LearningPage, error) {
	var p LearningPage
	account, err := a.learningAccount()
	if err != nil {
		return p, err
	}
	p.Account = account
	r, done, err := a.operationalRuntime()
	if err != nil {
		return p, err
	}
	defer done()
	p.Config, err = r.commercial.Learning(a.ctx, account)
	if err != nil {
		return p, err
	}
	p.Items, p.Actions, err = r.commercial.Lessons(a.ctx, account)
	if err != nil {
		return p, err
	}
	chats, err := a.chats.ConversationsAccount(a.ctx, accounts.Comercial, "")
	if err != nil {
		return p, err
	}
	svc := r.services[accounts.Comercial]
	if svc == nil {
		return p, errors.New("serviço comercial indisponível")
	}
	for _, c := range chats {
		jid, e := types.ParseJID(c.JID)
		if e == nil && svc.CanLearn(a.ctx, jid) {
			p.Contacts = append(p.Contacts, LearnContact{c.JID, c.Name})
		}
	}
	return p, nil
}
func (a *App) SaveLearning(account string, observe, use bool, ids []string) error {
	p, err := a.LearningData()
	if err != nil {
		return err
	}
	if p.Account != account {
		return errors.New("conta alterada, atualize a central")
	}
	allowed := map[string]bool{}
	for _, c := range p.Contacts {
		allowed[c.JID] = true
	}
	var chats []string
	for _, id := range ids {
		if allowed[id] {
			chats = append(chats, id)
			delete(allowed, id)
		}
	}
	sort.Strings(chats)
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	return r.commercial.ConfigureLearning(a.ctx, account, commercial.LearningSettings{Observe: observe, Use: use, Chats: chats})
}
func (a *App) ReviewLesson(account string, x commercial.Lesson, action string) error {
	current, err := a.learningAccount()
	if err != nil || current != account {
		return errors.New("confira a conta Comercial")
	}
	actor, err := user.Current()
	if err != nil {
		return err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	return r.commercial.Review(a.ctx, account, actor.Username, x, action)
}
func (a *App) AnalyzeHistory(account string, days int) (int, error) {
	if days < 1 || days > 90 {
		return 0, errors.New("escolha de 1 a 90 dias")
	}
	return a.scanLearning(a.ctx, account, days)
}
func (a *App) scanLearning(ctx context.Context, account string, days int) (int, error) {
	current, err := a.learningAccount()
	if err != nil || current != account {
		return 0, errors.New("confira a conta Comercial")
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return 0, err
	}
	cfg, err := r.commercial.Learning(ctx, account)
	done()
	if err != nil {
		return 0, err
	}
	now := time.Now().Unix()
	since := now - int64(days)*86400
	if days == 0 {
		if !cfg.Observe {
			return 0, nil
		}
		since = max(cfg.Since, now-3600)
	} else if len(cfg.Chats) == 0 {
		return 0, errors.New("salve as conversas autorizadas antes de analisar")
	}
	total := 0
	for _, id := range cfg.Chats {
		jid, e := types.ParseJID(id)
		if e != nil {
			continue
		}
		pairs, e := a.chats.LearningPairs(ctx, accounts.Comercial, id, since, now)
		if e != nil {
			return total, e
		}
		if len(pairs) == 0 {
			continue
		}
		if e = a.importLessons(ctx, account, jid, pairs, days == 0, &total); e != nil {
			return total, e
		}
	}
	return total, nil
}

func (a *App) importLessons(ctx context.Context, account string, jid types.JID, pairs []chat.LearningPair, live bool, total *int) error {
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	current, err := a.learningAccount()
	if err != nil || current != account {
		return errors.New("conta desconectada")
	}
	svc := r.services[accounts.Comercial]
	if svc == nil || !svc.CanLearn(ctx, jid) {
		return nil
	}
	cfg, err := r.commercial.Learning(ctx, account)
	if err != nil {
		return err
	}
	if !slices.Contains(cfg.Chats, jid.String()) || live && !cfg.Observe {
		return nil
	}
	for _, pair := range pairs {
		var sent int
		if err = r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM whatsapp_transport_sent WHERE message_id=?", pair.ID).Scan(&sent); err != nil {
			return err
		}
		if sent != 0 {
			continue
		}
		added, err := r.commercial.Suggest(ctx, account, pair.Question, pair.Answer)
		if err != nil {
			return err
		}
		if added {
			(*total)++
		}
	}
	return nil
}
func (a *App) learningLoop() {
	ticker := time.NewTicker(45 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			if account, e := a.learningAccount(); e == nil {
				if n, err := a.scanLearning(a.ctx, account, 0); err != nil {
					a.emitActivity("Aprendizado", "Não foi possível analisar as conversas autorizadas.", "error")
				} else if n > 0 {
					a.emitActivity("Aprendizado", "Novas sugestões aguardam revisão.", "success")
				}
			}
		}
	}
}

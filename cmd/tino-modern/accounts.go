package main

import (
	"encoding/base64"
	"fmt"
	"github.com/gadevsbr/tino/internal/accounts"
	"time"

	"github.com/gadevsbr/tino/internal/session"
	"github.com/skip2/go-qrcode"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// AccountDTO is one WhatsApp account as shown in the UI. Slice 1 of the
// two-account design: both sessions exist and can pair, Operação keeps the
// current behavior, Comercial only connects when the operator asks and does
// not process messages yet (routing by permission is slice 2).
type AccountDTO struct {
	ID            string          `json:"id"`
	Label         string          `json:"label"`
	Role          string          `json:"role"`
	Phone         string          `json:"phone"`
	Enabled       bool            `json:"enabled"`
	Authenticated bool            `json:"authenticated"`
	SessionSaved  bool            `json:"sessionSaved"`
	Text          string          `json:"text"`
	Permissions   map[string]bool `json:"permissions"`
}

func (a *App) managerFor(id string) (*session.Manager, error) {
	mgr, ok := a.mgrs[id]
	if !ok || mgr == nil {
		return nil, fmt.Errorf("conta desconhecida: %s", id)
	}
	return mgr, nil
}

func (a *App) GetAccounts() []AccountDTO {
	out := []AccountDTO{}
	for _, account := range a.accounts.List() {
		dto := AccountDTO{
			ID: account.ID, Label: account.Label, Role: account.Role,
			Phone: account.Phone, Enabled: account.Enabled, Permissions: account.Permissions,
		}
		if mgr, err := a.managerFor(account.ID); err == nil {
			dto.Authenticated = mgr.Client.IsLoggedIn()
			dto.SessionSaved = mgr.Client.Store.ID != nil
			if dto.SessionSaved && dto.Phone == "" {
				dto.Phone = mgr.Client.Store.ID.User
			}
		}
		switch {
		case !dto.Enabled:
			dto.Text = "Desligada"
		case dto.Authenticated:
			dto.Text = "Conectada e autenticada"
		case dto.SessionSaved:
			dto.Text = "Sessão salva, desconectada"
		default:
			dto.Text = "Não pareada"
		}
		out = append(out, dto)
	}
	return out
}

func (a *App) emitAccounts() {
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "accounts:changed", a.GetAccounts())
	}
	a.emitStatus()
}

// ConnectAccount pairs or reconnects one account, streaming its QR codes as
// {accountId, qr} on the pairing:qr event.
func (a *App) ConnectAccount(id string) error {
	account, ok := a.accounts.Get(id)
	if !ok {
		return fmt.Errorf("conta desconhecida: %s", id)
	}
	if !account.Enabled {
		return fmt.Errorf("a conta %s está desligada; ligue ela antes de conectar", account.Label)
	}
	mgr, err := a.managerFor(id)
	if err != nil {
		return err
	}
	a.emitActivity("Conexão", "Iniciando conexão da conta "+account.Label, "info")
	err = mgr.ConnectWithQR(a.ctx, true, func(content string) error {
		png, err := qrcode.Encode(content, qrcode.Medium, 420)
		if err != nil {
			return err
		}
		wailsRuntime.EventsEmit(a.ctx, "pairing:qr", map[string]string{
			"accountId": id,
			"qr":        "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
		})
		return nil
	})
	if err != nil {
		a.emitActivity("Conexão", account.Label+": "+err.Error(), "error")
		a.emitAccounts()
		return err
	}
	if mgr.Client.Store.ID != nil {
		if err := a.accounts.SetPhone(id, mgr.Client.Store.ID.User); err != nil {
			// Same number on both accounts would kick the first session
			// off; undo this pairing instead of keeping a broken state.
			_ = mgr.ResetLocalSession(a.ctx)
			a.emitActivity("Conexão", err.Error(), "error")
			a.emitAccounts()
			return err
		}
	}
	a.emitActivity("Conexão", "Conta "+account.Label+" autenticada com sucesso", "success")
	a.emitAccounts()
	return nil
}

func (a *App) ResetAccountSession(id string) error {
	account, ok := a.accounts.Get(id)
	if !ok {
		return fmt.Errorf("conta desconhecida: %s", id)
	}
	mgr, err := a.managerFor(id)
	if err != nil {
		return err
	}
	if err := mgr.ResetLocalSession(a.ctx); err != nil {
		return err
	}
	_ = a.accounts.SetPhone(id, "")
	accountID := id
	mgr.Client.AddEventHandler(func(raw any) { a.handleEventAccount(accountID, raw) })
	if err := a.restartHotelRuntime(); err != nil {
		return fmt.Errorf("reiniciar motor operacional: %w", err)
	}
	a.mu.Lock()
	a.flowStarted = false
	a.mu.Unlock()
	a.emitActivity("Sessão", "Credenciais da conta "+account.Label+" removidas; histórico preservado", "info")
	a.emitAccounts()
	return nil
}

func (a *App) SetAccountEnabled(id string, enabled bool) error {
	if err := a.accounts.SetEnabled(id, enabled, "ui"); err != nil {
		return err
	}
	if !enabled {
		if p := a.guards[id]; p != nil {
			p.Online.Store(0)
		}
		if mgr, err := a.managerFor(id); err == nil {
			mgr.Client.Disconnect()
		}
	}
	a.emitAccounts()
	return nil
}

func (a *App) SetAccountPermission(id, capability string, allowed bool) error {
	if allowed && (capability == accounts.CapGuestService || capability == accounts.CapAnswerUnknown) {
		r, done, err := a.operationalRuntime()
		if err != nil {
			return err
		}
		if svc := r.services[id]; svc != nil && a.mgrs[id].Client.Store.ID != nil {
			_, err = svc.Snapshot(a.ctx, time.Now(), true)
		}
		done()
		if err != nil {
			return err
		}
	}
	if err := a.accounts.SetPermission(id, capability, allowed, "ui"); err != nil {
		return err
	}
	a.emitAccounts()
	return nil
}

type AccountAuditDTO struct {
	AccountID string `json:"accountId"`
	Actor     string `json:"actor"`
	Change    string `json:"change"`
	At        string `json:"at"`
}

func (a *App) GetAccountAudit() []AccountAuditDTO {
	out := []AccountAuditDTO{}
	for _, entry := range a.accounts.Audit() {
		out = append(out, AccountAuditDTO{AccountID: entry.AccountID, Actor: entry.Actor, Change: entry.Change, At: entry.At.Format("2006-01-02 15:04:05")})
	}
	return out
}

func (a *App) GetHomeAccount() string { return a.accounts.HomeAccount() }

func (a *App) SetHomeAccount(id string) error {
	if err := a.accounts.SetHomeAccount(id, "ui"); err != nil {
		return err
	}
	a.emitAccounts()
	return nil
}

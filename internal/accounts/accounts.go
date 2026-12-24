// Package accounts holds the two WhatsApp accounts the Tino can connect
// (Comercial and Operação), their per-account permissions and an audit trail
// of permission changes. Both accounts share the same operational database;
// only their WhatsApp sessions are isolated. See the design recorded in
// project-memory/status.md (Etapa 82).
package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	Comercial = "comercial"
	Operacao  = "operacao"
)

// Capability names. Permissions are checked by account before any message
// processing: a command arriving on an account without the capability is
// refused even when the sender is an authorized operator.
const (
	CapGuestService     = "atendimento"
	CapQuote            = "orcamento"
	CapCreatePreReserve = "criar_pre_reserva"
	CapApprove          = "aprovar"
	CapCommands         = "comandos"
	CapFinance          = "financeiro"
	CapInternalAlerts   = "alertas_internos"
	CapProactiveSend    = "envio_proativo"
	CapAnswerUnknown    = "responder_desconhecido"
)

// Capabilities lists every known capability in display order.
var Capabilities = []string{
	CapGuestService, CapQuote, CapCreatePreReserve, CapApprove, CapCommands,
	CapFinance, CapInternalAlerts, CapProactiveSend, CapAnswerUnknown,
}

type Account struct {
	ID          string          `json:"id"`
	Role        string          `json:"role"`
	Label       string          `json:"label"`
	Phone       string          `json:"phone,omitempty"`
	Enabled     bool            `json:"enabled"`
	Permissions map[string]bool `json:"permissions"`
}

func (a Account) Can(capability string) bool {
	return a.Enabled && a.Permissions[capability]
}

type AuditEntry struct {
	AccountID string    `json:"accountId"`
	Actor     string    `json:"actor"`
	Change    string    `json:"change"`
	At        time.Time `json:"at"`
}

type fileShape struct {
	Accounts    []Account    `json:"accounts"`
	Audit       []AuditEntry `json:"audit"`
	HomeAccount string       `json:"homeAccount,omitempty"`
}

// Presets returns the two accounts with their starting permissions. Approval
// stays on Comercial, as it works today; Operação only receives an
// informative copy of approval requests, so it has no approval capability.
func Presets() []Account {
	return []Account{
		{
			ID: Comercial, Role: Comercial, Label: "Comercial", Enabled: false,
			Permissions: map[string]bool{
				CapGuestService: true, CapQuote: true, CapCreatePreReserve: true,
				CapApprove: true, CapCommands: false, CapFinance: false,
				CapInternalAlerts: false, CapProactiveSend: true, CapAnswerUnknown: true,
			},
		},
		{
			ID: Operacao, Role: Operacao, Label: "Operação", Enabled: true,
			Permissions: map[string]bool{
				CapGuestService: false, CapQuote: false, CapCreatePreReserve: false,
				CapApprove: false, CapCommands: true, CapFinance: true,
				CapInternalAlerts: true, CapProactiveSend: false, CapAnswerUnknown: false,
			},
		},
	}
}

type Registry struct {
	path string
	mu   sync.RWMutex
	data fileShape
}

// Open loads the registry from path, creating it with presets on first use.
// Unknown or missing capabilities in an existing file are filled from the
// preset so upgrades never silently drop a permission key.
func Open(path string) (*Registry, error) {
	r := &Registry{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		r.data.Accounts = Presets()
		return r, r.saveLocked()
	}
	if err != nil {
		return nil, fmt.Errorf("ler contas do WhatsApp: %w", err)
	}
	if err := json.Unmarshal(raw, &r.data); err != nil {
		return nil, fmt.Errorf("interpretar contas do WhatsApp: %w", err)
	}
	changed := false
	for _, preset := range Presets() {
		idx := r.indexLocked(preset.ID)
		if idx < 0 {
			r.data.Accounts = append(r.data.Accounts, preset)
			changed = true
			continue
		}
		if r.data.Accounts[idx].Permissions == nil {
			r.data.Accounts[idx].Permissions = map[string]bool{}
		}
		for _, capability := range Capabilities {
			if _, ok := r.data.Accounts[idx].Permissions[capability]; !ok {
				r.data.Accounts[idx].Permissions[capability] = preset.Permissions[capability]
				changed = true
			}
		}
	}
	if changed {
		if err := r.saveLocked(); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *Registry) indexLocked(id string) int {
	for i, account := range r.data.Accounts {
		if account.ID == id {
			return i
		}
	}
	return -1
}

func (r *Registry) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(r.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

// List returns copies of both accounts in preset order.
func (r *Registry) List() []Account {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Account, 0, len(r.data.Accounts))
	for _, preset := range Presets() {
		if idx := r.indexLocked(preset.ID); idx >= 0 {
			out = append(out, clone(r.data.Accounts[idx]))
		}
	}
	return out
}

func (r *Registry) Get(id string) (Account, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if idx := r.indexLocked(id); idx >= 0 {
		return clone(r.data.Accounts[idx]), true
	}
	return Account{}, false
}

func clone(account Account) Account {
	perms := make(map[string]bool, len(account.Permissions))
	for k, v := range account.Permissions {
		perms[k] = v
	}
	account.Permissions = perms
	return account
}

func (r *Registry) mutate(id, actor, change string, apply func(*Account)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.indexLocked(id)
	if idx < 0 {
		return fmt.Errorf("conta desconhecida: %s", id)
	}
	apply(&r.data.Accounts[idx])
	r.data.Audit = append(r.data.Audit, AuditEntry{AccountID: id, Actor: actor, Change: change, At: time.Now()})
	if len(r.data.Audit) > 500 {
		r.data.Audit = r.data.Audit[len(r.data.Audit)-500:]
	}
	return r.saveLocked()
}

func (r *Registry) SetEnabled(id string, enabled bool, actor string) error {
	return r.mutate(id, actor, fmt.Sprintf("enabled: %v", enabled), func(a *Account) { a.Enabled = enabled })
}

func (r *Registry) SetPermission(id, capability string, allowed bool, actor string) error {
	known := false
	for _, candidate := range Capabilities {
		if candidate == capability {
			known = true
			break
		}
	}
	if !known {
		return fmt.Errorf("permissão desconhecida: %s", capability)
	}
	return r.mutate(id, actor, fmt.Sprintf("%s: %v", capability, allowed), func(a *Account) {
		if a.Permissions == nil {
			a.Permissions = map[string]bool{}
		}
		a.Permissions[capability] = allowed
	})
}

// SetPhone records the paired number. It refuses to register the same number
// on both accounts, which would kick the first session off WhatsApp.
func (r *Registry) SetPhone(id, phone string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.indexLocked(id)
	if idx < 0 {
		return fmt.Errorf("conta desconhecida: %s", id)
	}
	if phone != "" {
		for _, other := range r.data.Accounts {
			if other.ID != id && other.Phone == phone {
				return fmt.Errorf("o número %s já está pareado na conta %s; use um número diferente em cada conta", phone, other.Label)
			}
		}
	}
	r.data.Accounts[idx].Phone = phone
	return r.saveLocked()
}

func (r *Registry) Audit() []AuditEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := append([]AuditEntry(nil), r.data.Audit...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

// HomeAccount is which account's conversations open by default on the app
// home (Conversas). Empty means automatic: Comercial when paired, else
// Operação.
func (r *Registry) HomeAccount() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.data.HomeAccount
}

func (r *Registry) SetHomeAccount(id, actor string) error {
	if id != "" && id != Comercial && id != Operacao {
		return fmt.Errorf("conta desconhecida: %s", id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data.HomeAccount = id
	r.data.Audit = append(r.data.Audit, AuditEntry{AccountID: id, Actor: actor, Change: "conta da home: " + id, At: time.Now()})
	return r.saveLocked()
}

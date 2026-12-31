package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	"github.com/gadevsbr/tino/internal/assistente/rooms"
)

type RoomDTO struct {
	Number, Floor, Guests           int
	Status, StatusLabel, Note       string
	BitzCategory, BitzCategoryLabel string
	UpdatedAt                       string
}
type RoomUpdateRequest struct {
	Number, Guests             int
	Status, Note, BitzCategory string
	CheckoutDate               string
}
type RoomAutomationDTO struct{ CheckinOperator string }
type RoomHistoryDTO struct{ Old, OldLabel, New, NewLabel, At string }
type CommercialConfigDTO struct {
	Mode          string
	Allowlist     []string
	Epoch         int64
	GroupPhone    string
	FinalMessage1 string
	FinalMessage2 string
	FinalMessage3 string
	FinalMessage4 string
}
type BitzConfigDTO struct {
	Enabled       bool
	PasswordSet   bool
	BaseURL       string
	Username      string
	Password      string
	BotCPF        string
	ApproverPhone string
	ApprovedText  string
}
type CatalogDTO struct {
	Account, Category, Title, ProductID, Owner, Description, Currency, Price string
	HasImage                                                        bool
}
type BackupDTO struct {
	Available                            bool
	Path, CreatedAt, DataDir             string
	Connected, Authenticated, DatabaseOK bool
	Account                              string
}

func (a *App) ListRooms() ([]RoomDTO, error) {
	if err := a.requireCapability("rooms"); err != nil {
		return nil, err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return nil, err
	}
	defer done()
	items, err := r.rooms.ListAll(a.ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RoomDTO, 0, len(items))
	for _, x := range items {
		out = append(out, roomDTO(x))
	}
	return out, nil
}

func (a *App) UpdateRoom(req RoomUpdateRequest) error {
	if err := a.requireCapability("rooms"); err != nil {
		return err
	}
	status := rooms.Status(strings.TrimSpace(req.Status))
	if !status.Valid() {
		return errors.New("situação de quarto inválida")
	}
	if req.Number < 101 || req.Number > 226 {
		return errors.New("número de quarto inválido")
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	id := fmt.Sprintf("ui-room-%d-%d", req.Number, time.Now().UnixNano())
	if status == rooms.Entry {
		if _, _, err = r.rooms.ScheduleEntry(a.ctx, req.Number, req.Guests, strings.TrimSpace(req.CheckoutDate), "Tino UI", "UI", id, time.Now()); err != nil {
			if errors.Is(err, rooms.ErrInvalidCheckout) {
				return errors.New("informe uma data de saída posterior à entrada")
			}
			return err
		}
	} else if _, _, err = r.rooms.UpdateStatusWithGuests(a.ctx, req.Number, status, req.Guests, "Tino UI", "UI", id); err != nil {
		return err
	}
	if err = r.rooms.SetObservation(a.ctx, req.Number, strings.TrimSpace(req.Note)); err != nil {
		return err
	}
	if err = r.rooms.SetBitzCategory(a.ctx, req.Number, req.BitzCategory); err != nil {
		return err
	}
	if a.eventsReady {
		a.emitActivity("Quarto atualizado", fmt.Sprintf("Quarto %d alterado pela interface", req.Number), "success")
	}
	return nil
}

func (a *App) GetRoomAutomation() (RoomAutomationDTO, error) {
	if err := a.requireCapability("rooms"); err != nil {
		return RoomAutomationDTO{}, err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return RoomAutomationDTO{}, err
	}
	defer done()
	phone, err := r.rooms.CheckinOperator(a.ctx)
	return RoomAutomationDTO{CheckinOperator: phone}, err
}

func (a *App) SaveRoomAutomation(cfg RoomAutomationDTO) error {
	if err := a.requireCapability("rooms"); err != nil {
		return err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	phone := ""
	for _, char := range cfg.CheckinOperator {
		if char >= '0' && char <= '9' {
			phone += string(char)
		}
	}
	if len(phone) < 10 || len(phone) > 15 {
		return errors.New("informe o WhatsApp do operador com DDI")
	}
	if !r.service.IsAuthorizedNumber(phone) {
		return errors.New("cadastre esse telefone primeiro em Central de recursos > Operadores do WhatsApp")
	}
	return r.rooms.SetCheckinOperator(a.ctx, phone)
}

func (a *App) RoomHistory(number int) ([]RoomHistoryDTO, error) {
	r, done, err := a.operationalRuntime()
	if err != nil {
		return nil, err
	}
	defer done()
	items, err := r.rooms.History(a.ctx, number, 50)
	if err != nil {
		return nil, err
	}
	out := make([]RoomHistoryDTO, 0, len(items))
	for _, x := range items {
		out = append(out, RoomHistoryDTO{Old: string(x.Old), OldLabel: x.Old.Label(), New: string(x.New), NewLabel: x.New.Label(), At: x.CreatedAt.Format(time.RFC3339)})
	}
	return out, nil
}

func (a *App) GetCommercialConfig() (CommercialConfigDTO, error) {
	r, done, err := a.operationalRuntime()
	if err != nil {
		return CommercialConfigDTO{}, err
	}
	defer done()
	account, err := a.accountJID()
	if err != nil {
		return CommercialConfigDTO{}, err
	}
	cfg, err := r.commercial.Configuration(a.ctx, account)
	return CommercialConfigDTO{Mode: string(cfg.Mode), Allowlist: cfg.Allowlist, Epoch: cfg.Epoch, GroupPhone: cfg.GroupPhone, FinalMessage1: cfg.FinalMessage1, FinalMessage2: cfg.FinalMessage2, FinalMessage3: cfg.FinalMessage3, FinalMessage4: cfg.FinalMessage4}, err
}

func (a *App) SaveCommercialConfig(cfg CommercialConfigDTO) error {
	if err := a.requireCapability("commercial"); err != nil {
		return err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	account, err := a.accountJID()
	if err != nil {
		return err
	}
	allow := make([]string, 0, len(cfg.Allowlist))
	for _, raw := range cfg.Allowlist {
		n := digitsOnly(raw)
		if len(n) < 10 || len(n) > 15 {
			return fmt.Errorf("telefone de teste inválido: %s", raw)
		}
		allow = append(allow, n)
	}
	groupPhone := digitsOnly(cfg.GroupPhone)
	if len(groupPhone) < 10 || len(groupPhone) > 15 {
		return errors.New("telefone do setor de grupos precisa ter DDI e entre 10 e 15 dígitos")
	}
	conf := commercial.Config{Mode: commercial.Mode(cfg.Mode), Allowlist: allow, GroupPhone: groupPhone, FinalMessage1: cfg.FinalMessage1, FinalMessage2: cfg.FinalMessage2, FinalMessage3: cfg.FinalMessage3, FinalMessage4: cfg.FinalMessage4}
	// Save under every connected account: guests are served by Comercial,
	// the desktop session is Operacao.
	saved := map[string]bool{}
	for _, mgr := range a.mgrs {
		if mgr == nil || mgr.Client.Store.ID == nil {
			continue
		}
		jid := mgr.Client.Store.ID.ToNonAD().String()
		if saved[jid] {
			continue
		}
		saved[jid] = true
		if err = r.commercial.Configure(a.ctx, jid, conf); err != nil {
			return err
		}
	}
	if !saved[account] {
		if err = r.commercial.Configure(a.ctx, account, conf); err != nil {
			return err
		}
	}
	if a.eventsReady {
		a.emitActivity("Atendimento comercial", "Modo alterado para "+cfg.Mode, "success")
	}
	return nil
}

func (a *App) GetBitzConfig() (BitzConfigDTO, error) {
	r, done, err := a.operationalRuntime()
	if err != nil {
		return BitzConfigDTO{}, err
	}
	defer done()
	cfg, err := r.bitz.Public(a.ctx)
	return BitzConfigDTO{Enabled: cfg.Enabled, PasswordSet: cfg.PasswordSet, BaseURL: cfg.BaseURL, Username: cfg.Username, BotCPF: cfg.BotCPF, ApproverPhone: cfg.ApproverPhone, ApprovedText: cfg.ApprovedText}, err
}

func (a *App) SaveBitzConfig(cfg BitzConfigDTO) error {
	if err := a.requireCapability("commercial"); err != nil {
		return err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	err = r.bitz.Save(a.ctx, bitz.PublicConfig{Enabled: cfg.Enabled, BaseURL: cfg.BaseURL, Username: cfg.Username, BotCPF: cfg.BotCPF, ApproverPhone: cfg.ApproverPhone, ApprovedText: cfg.ApprovedText}, cfg.Password)
	if err == nil && a.eventsReady {
		a.emitActivity("Integração Bitz", "Configuração segura atualizada", "success")
	}
	return err
}

func (a *App) TestBitzAccess() error {
	if err := a.requireCapability("commercial"); err != nil {
		return err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	cfg, password, err := r.bitz.TestCredentials(a.ctx)
	if err != nil {
		return err
	}
	return bitz.NewBrowserRunner().TestAccess(a.ctx, cfg, password)
}

func (a *App) ListCatalog() ([]CatalogDTO, error) {
	if err := a.requireCapability("commercial"); err != nil {
		return nil, err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return nil, err
	}
	defer done()
	items, err := r.catalog.ListAll(a.ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CatalogDTO, 0, len(items))
	for _, x := range items {
		p := x.Payload.GetProduct()
		price := ""
		if p.PriceAmount1000 != nil {
			price = fmt.Sprintf("%.2f", float64(p.GetPriceAmount1000())/1000)
		}
		out = append(out, CatalogDTO{Account: x.AccountJID, Category: x.CategoryID, Title: p.GetTitle(), ProductID: p.GetProductID(), Owner: x.OwnerJID, Description: p.GetDescription(), Currency: p.GetCurrencyCode(), Price: price, HasImage: len(x.Image) > 0})
	}
	return out, nil
}

func (a *App) DeleteCatalogItem(account, category string) error {
	if err := a.requireCapability("commercial"); err != nil {
		return err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	if err = r.catalog.Delete(a.ctx, account, category); errors.Is(err, sql.ErrNoRows) {
		return errors.New("produto não encontrado")
	}
	return err
}

func (a *App) GetBackupStatus() (BackupDTO, error) {
	r, done, err := a.operationalRuntime()
	if err != nil {
		return BackupDTO{}, err
	}
	defer done()
	result := BackupDTO{DataDir: r.dataDir, Connected: a.mgr.Client.IsConnected(), Authenticated: a.mgr.Client.IsLoggedIn()}
	result.DatabaseOK = r.db.PingContext(a.ctx) == nil
	if a.mgr.Client.Store.ID != nil {
		result.Account = a.mgr.Client.Store.ID.ToNonAD().String()
	}
	latest, err := r.backup.Latest(a.ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return BackupDTO{}, err
	}
	result.Available = true
	result.Path = latest.Path
	result.CreatedAt = latest.CreatedAt
	return result, nil
}

func (a *App) RunBackup() (BackupDTO, error) {
	if err := a.requireCapability("backup"); err != nil {
		return BackupDTO{}, err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return BackupDTO{}, err
	}
	defer done()
	path, err := r.backup.Run(a.ctx, time.Now())
	if err != nil {
		return BackupDTO{}, err
	}
	if a.eventsReady {
		a.emitActivity("Backup operacional", filepathBase(path)+" criado e verificado", "success")
	}
	return BackupDTO{Available: true, Path: path, CreatedAt: time.Now().Format(time.RFC3339), DataDir: r.dataDir, Connected: a.mgr.Client.IsConnected(), Authenticated: a.mgr.Client.IsLoggedIn(), DatabaseOK: true}, nil
}

func (a *App) accountJID() (string, error) {
	if a.mgr.Client.Store.ID == nil {
		return "", errors.New("conecte uma conta WhatsApp para gerenciar este recurso")
	}
	return a.mgr.Client.Store.ID.ToNonAD().String(), nil
}
func roomDTO(x rooms.Room) RoomDTO {
	return RoomDTO{Number: x.Number, Floor: x.Floor, Guests: x.GuestCount, Status: string(x.Status), StatusLabel: x.Status.Label(), Note: x.Observation, BitzCategory: x.BitzCategory, BitzCategoryLabel: rooms.BitzCategoryLabel(x.BitzCategory), UpdatedAt: x.UpdatedAt.Format(time.RFC3339)}
}
func filepathBase(path string) string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

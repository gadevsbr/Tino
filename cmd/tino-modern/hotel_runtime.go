package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gadevsbr/tino/internal/accounts"
	"github.com/gadevsbr/tino/internal/assistente/advances"
	assistapp "github.com/gadevsbr/tino/internal/assistente/app"
	"github.com/gadevsbr/tino/internal/assistente/backup"
	"github.com/gadevsbr/tino/internal/assistente/bitz"
	"github.com/gadevsbr/tino/internal/assistente/cash"
	"github.com/gadevsbr/tino/internal/assistente/catalog"
	"github.com/gadevsbr/tino/internal/assistente/commercial"
	assistconfig "github.com/gadevsbr/tino/internal/assistente/config"
	"github.com/gadevsbr/tino/internal/assistente/conversation"
	assistdb "github.com/gadevsbr/tino/internal/assistente/database"
	"github.com/gadevsbr/tino/internal/assistente/extratos"
	"github.com/gadevsbr/tino/internal/assistente/guestai"
	"github.com/gadevsbr/tino/internal/assistente/reports"
	"github.com/gadevsbr/tino/internal/assistente/rooms"
	assistwa "github.com/gadevsbr/tino/internal/assistente/whatsapp"
	"github.com/gadevsbr/tino/internal/capability"
	"github.com/gadevsbr/tino/internal/controlpanel"
	"github.com/gadevsbr/tino/internal/flow"
	"github.com/gadevsbr/tino/internal/governance"
	"go.mau.fi/whatsmeow"
	"strconv"
)

type hotelRuntime struct {
	db         *sql.DB
	service    *assistwa.Service
	services   map[string]*assistwa.Service
	cancel     context.CancelFunc
	dataDir    string
	zone       *time.Location
	rooms      *rooms.Repository
	cash       *cash.Repository
	advances   *advances.Repository
	extratos   *extratos.Repository
	reports    *reports.Generator
	commercial *commercial.Service
	catalog    *catalog.Repository
	backup     *backup.Manager
	bitz       *bitz.Store
	panel      *controlpanel.Store
	panelMu    sync.RWMutex
	panelState string
	version    string
	client     *whatsmeow.Client
	// onPanelRefresh re-reads the Bitz UH panel on demand (housekeeper button).
	onPanelRefresh func(context.Context) error
	// onRoomDone releases the room in Bitz after housekeeping.
	onRoomDone func(context.Context, int, string, string) (string, error)
}

func openHotelRuntime(parent context.Context, dataDir, version string, settings capability.Settings, clients map[string]*whatsmeow.Client, registry *accounts.Registry, guards map[string]*assistwa.Protection, markUnread func(context.Context, string) error) (*hotelRuntime, error) {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		location = time.Local
	}
	operationsDir := filepath.Join(dataDir, "operations")
	db, err := assistdb.Open(parent, filepath.Join(operationsDir, "hotel.db"))
	if err != nil {
		return nil, fmt.Errorf("abrir banco operacional: %w", err)
	}
	authorized := make(map[string]struct{}, len(settings.Operators))
	for _, number := range settings.Operators {
		authorized[number] = struct{}{}
	}
	cfg := assistconfig.Config{Authorized: authorized, Timezone: location, DataDir: operationsDir, ReportRetentionDays: 7, BackupRetentionDays: 30, LogRetentionDays: 14, DailySummaryHour: 17, BackupHour: 16}
	roomRepo := rooms.NewRepository(db, location)
	cashRepo := cash.NewRepository(db, location)
	advanceRepo := advances.NewRepository(db, location)
	application := assistapp.New(roomRepo, conversation.NewRepository(db)).EnableCash(cashRepo).EnableAdvances(advanceRepo)
	capStore := capability.NewStore(filepath.Join(dataDir, "capabilities.json"))
	groq := guestai.NewClient(guestai.NewStore(filepath.Join(operationsDir, "guest-ai-config.json")))
	assist := func(ctx context.Context, req commercial.DialogueRequest) (commercial.DialogueAnswer, error) {
		cloudflare := func() (commercial.DialogueAnswer, error) {
			ai, err := flow.ConfiguredAI(capStore)
			if err != nil {
				return commercial.DialogueAnswer{}, err
			}
			if ai == nil {
				return commercial.DialogueAnswer{}, fmt.Errorf("Cloudflare IA desativada")
			}
			return ai.Converse(ctx, req)
		}
		if req.Task == "phrase" {
			if answer, err := groq.Converse(ctx, req); err == nil {
				return answer, nil
			}
			return cloudflare()
		}
		if answer, err := cloudflare(); err == nil && answer.Understood {
			return answer, nil
		}
		return groq.Converse(ctx, req)
	}
	application.EnableGuestAssistant(assist)
	// One service per WhatsApp account over the same operational database.
	// Permissions are read live from the registry on every message.
	services := map[string]*assistwa.Service{}
	for _, account := range registry.List() {
		client := clients[account.ID]
		if client == nil {
			continue
		}
		svc, err := assistwa.NewWithClient(parent, cfg, db, application, client, guards[account.ID])
		if err != nil {
			_ = db.Close()
			return nil, err
		}
		accountID := account.ID
		svc.SetAccount(account.ID, account.Label, func() accounts.Account {
			current, _ := registry.Get(accountID)
			return current
		})
		svc.SetMarkUnread(markUnread)
		svc.SetGuestAssistant(assist)
		svc.SetTranscriber(groq.Transcribe)
		services[account.ID] = svc
	}
	service := services[accounts.Operacao]
	if service == nil {
		_ = db.Close()
		return nil, fmt.Errorf("conta Operação sem cliente WhatsApp")
	}
	if comercial := services[accounts.Comercial]; comercial != nil {
		comercial.SetApprovalCopyPeer(service)
	}
	// Internal operations/messaging callbacks belong to Operação.
	application.EnableOperations(service.RunBackupExported, service.BackupStatusExported, service.HealthExported)
	application.EnableMessaging(service.AuthorizeExported, service.ListGroupsExported, service.SendReportsExported)
	ctx, cancel := context.WithCancel(parent)
	// Scheduler (alerts, summary, backup) runs once, on Operação.
	service.StartAttached(ctx)
	for _, transport := range services {
		go transport.RunQuoteReminderLoop(ctx)
	}
	commercialService, err := commercial.New(parent, db, func(context.Context, string, string, string) (commercial.QuoteReply, error) {
		return commercial.QuoteReply{}, nil
	})
	if err != nil {
		cancel()
		service.Close()
		_ = db.Close()
		return nil, err
	}
	catalogRepo := catalog.NewRepository(db)
	if err := catalogRepo.EnsureSchema(parent); err != nil {
		cancel()
		service.Close()
		_ = db.Close()
		return nil, err
	}
	commercialService.BeforeActivation = func(ctx context.Context, account string, at time.Time) error {
		for _, svc := range services {
			if err := svc.Activate(ctx, account, at); err != nil {
				return err
			}
		}
		return nil
	}
	runtime := &hotelRuntime{db: db, service: service, services: services, cancel: cancel, dataDir: operationsDir, zone: location, rooms: roomRepo, cash: cashRepo, advances: advanceRepo, extratos: extratos.NewRepository(db), reports: reports.New(location), commercial: commercialService, catalog: catalogRepo, backup: backup.New(db, operationsDir, cfg.BackupRetentionDays, location), bitz: bitz.NewStore(filepath.Join(operationsDir, "bitz-config.json")), panel: controlpanel.NewStore(filepath.Join(dataDir, "control-panel.json")), version: version, client: clients[accounts.Operacao]}
	go runtime.runControlPanel(ctx)
	return runtime, nil
}

func (r *hotelRuntime) setPanelState(value string) {
	r.panelMu.Lock()
	r.panelState = value
	r.panelMu.Unlock()
}

func (r *hotelRuntime) controlPanelState() string {
	r.panelMu.RLock()
	defer r.panelMu.RUnlock()
	return r.panelState
}

func (r *hotelRuntime) runControlPanel(ctx context.Context) {
	for {
		cfg, token, err := r.panel.Load()
		if err != nil {
			r.setPanelState("Erro de configuração: " + err.Error())
		} else if !cfg.Enabled {
			r.setPanelState("Desativado")
		} else {
			contacts, loadErr := r.commercial.Pipeline(ctx)
			if loadErr != nil {
				r.setPanelState("Falha ao ler o funil: " + loadErr.Error())
			} else {
				snapshot := controlpanel.Snapshot{Version: r.version, Contacts: make([]controlpanel.Contact, 0, len(contacts)), Failures: r.panelFailures(ctx)}
				for _, item := range contacts {
					snapshot.Contacts = append(snapshot.Contacts, controlpanel.Contact{Account: item.Account, Contact: item.Contact, Stage: item.Stage, LastSeen: item.LastSeen, CheckIn: item.CheckIn, CheckOut: item.CheckOut, Paused: item.Paused, QuoteActive: item.QuoteActive, AwaitingChoice: item.AwaitingChoice, Adults: item.Adults, Children: item.Children, Rooms: item.Rooms, Categories: item.Categories, SelectedCategories: item.SelectedCategories, PreReservationCode: item.PreReservationCode, PreReservationStatus: item.PreReservationStatus})
				}
				snapshot.Health = r.panelHealth(ctx, snapshot.Contacts)
				snapshot.Governance = r.governanceSnapshot()
				client := controlpanel.Client{Endpoint: cfg.Endpoint, Token: token, InstanceID: cfg.InstanceID}
				commands, syncErr := client.Sync(ctx, snapshot)
				if syncErr != nil {
					r.setPanelState("Sem conexão: " + syncErr.Error())
				} else {
					for _, command := range commands {
						runErr := r.executePanelCommand(ctx, command)
						if ackErr := client.Ack(ctx, command.ID, runErr); ackErr != nil {
							r.setPanelState("Falha ao confirmar comando: " + ackErr.Error())
							break
						}
					}
					if len(commands) == 0 || !strings.HasPrefix(r.controlPanelState(), "Falha") {
						r.setPanelState("Sincronizado")
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func consumptionText(payload string) string {
	if strings.TrimSpace(payload) == "" {
		return ""
	}
	var data struct {
		Consumption []struct {
			Item string `json:"item"`
			Qty  int    `json:"qty"`
		} `json:"consumption"`
	}
	if json.Unmarshal([]byte(payload), &data) != nil {
		return ""
	}
	lines := []string{}
	for _, item := range data.Consumption {
		if item.Qty > 0 && strings.TrimSpace(item.Item) != "" {
			lines = append(lines, fmt.Sprintf("• %dx %s", item.Qty, item.Item))
		}
	}
	return strings.Join(lines, "\n")
}

func (r *hotelRuntime) executePanelCommand(ctx context.Context, command controlpanel.Command) error {
	switch command.Action {
	case "pause", "takeover":
		return r.commercial.Pause(ctx, command.Account, command.Contact)
	case "resume":
		return r.commercial.Resume(ctx, command.Account, command.Contact)
	case "restart_quote":
		return r.commercial.Reset(ctx, command.Account, command.Contact)
	case "complete":
		return r.commercial.Reset(ctx, command.Account, command.Contact)
	case "panel_refresh":
		if r.onPanelRefresh == nil {
			return errors.New("leitura do painel indisponível")
		}
		return r.onPanelRefresh(ctx)
	case "governance_reset":
		return governance.NewStore(r.dataDir).ClearHistory()
	case "room_release":
		room, err := strconv.Atoi(command.Contact)
		if err != nil {
			return fmt.Errorf("quarto inválido: %s", command.Contact)
		}
		store := governance.NewStore(r.dataDir)
		today := time.Now().In(r.zone).Format("2006-01-02")
		if r.onRoomDone == nil {
			return errors.New("aviso no grupo indisponível")
		}
		status, err := r.onRoomDone(ctx, room, command.Account, consumptionText(command.Payload))
		if err != nil {
			_ = store.SetRelease(room, today, "failed: "+err.Error())
			return err
		}
		_ = store.SetRelease(room, today, status)
		return nil
	case "room_assume", "room_done":
		room, err := strconv.Atoi(command.Contact)
		if err != nil {
			return fmt.Errorf("quarto inválido: %s", command.Contact)
		}
		store := governance.NewStore(r.dataDir)
		today := time.Now().In(r.zone).Format("2006-01-02")
		if command.Action == "room_assume" {
			return store.Assume(room, command.Account, today, time.Now().In(r.zone))
		}
		if err := store.Done(room, command.Account, today, time.Now().In(r.zone)); err != nil {
			return err
		}
		if r.onRoomDone != nil {
			status, err := r.onRoomDone(ctx, room, command.Account, consumptionText(command.Payload))
			if err != nil {
				_ = store.SetRelease(room, today, "failed: "+err.Error())
				return err
			}
			_ = store.SetRelease(room, today, status)
		}
		return nil
	default:
		return fmt.Errorf("comando do painel não permitido: %s", command.Action)
	}
}

func (r *hotelRuntime) panelFailures(ctx context.Context) []controlpanel.Failure {
	failures, err := r.commercial.Failures(ctx, 100)
	if err != nil {
		return nil
	}
	items := make([]controlpanel.Failure, 0, len(failures))
	for _, failure := range failures {
		items = append(items, controlpanel.Failure{ID: failure.ID, Source: failure.Source, Contact: failure.Contact, Message: failure.Message, CreatedAt: failure.At})
	}
	return items
}

func (r *hotelRuntime) Close() {
	if r == nil {
		return
	}
	if r.cancel != nil {
		r.cancel()
	}
	for _, svc := range r.services {
		svc.Close()
	}
	if r.db != nil {
		_ = r.db.Close()
	}
}

func (r *hotelRuntime) governanceSnapshot() controlpanel.Governance {
	store := governance.NewStore(r.dataDir)
	out := controlpanel.Governance{}
	for _, item := range store.Housekeepers() {
		out.Housekeepers = append(out.Housekeepers, controlpanel.GovernanceHousekeeper{Name: item.Name, PinHash: item.PinHash})
	}
	snapshot, ok := bitz.NewPanelStore(r.dataDir).Latest()
	if !ok {
		return out
	}
	out.ReadAt = snapshot.ReadAt.Format(time.RFC3339)
	today := time.Now().In(r.zone).Format("2006-01-02")
	for _, item := range store.Queue(snapshot, today) {
		out.Queue = append(out.Queue, controlpanel.GovernanceItem{Room: item.Room, Category: item.Category, Kind: item.Kind, Period: item.Period, State: item.State, By: item.By, Release: item.Release})
	}
	return out
}

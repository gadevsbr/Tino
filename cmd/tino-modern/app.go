package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gadevsbr/tino/internal/accounts"
	assistwa "github.com/gadevsbr/tino/internal/assistente/whatsapp"
	"github.com/gadevsbr/tino/internal/audit"
	"github.com/gadevsbr/tino/internal/batch"
	"github.com/gadevsbr/tino/internal/capability"
	"github.com/gadevsbr/tino/internal/chat"
	"github.com/gadevsbr/tino/internal/config"
	"github.com/gadevsbr/tino/internal/flow"
	"github.com/gadevsbr/tino/internal/session"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type App struct {
	guards       map[string]*assistwa.Protection
	ctx          context.Context
	cfg          config.Config
	mgr          *session.Manager
	mgrs         map[string]*session.Manager
	accounts     *accounts.Registry
	chats        *chat.Store
	capabilities *capability.Store
	flowDef      flow.Definition
	version      string
	flowStarted  bool
	flowHandler  uint32
	mu           sync.Mutex
	hotelMu      sync.Mutex
	updateMu     sync.Mutex
	hotel        *hotelRuntime
	eventsReady  bool
	botError     string
}

type StatusDTO struct {
	Authenticated bool   `json:"authenticated"`
	SessionSaved  bool   `json:"sessionSaved"`
	Text          string `json:"text"`
	Profile       string `json:"profile"`
	Version       string `json:"version"`
	BotReady      bool   `json:"botReady"`
	BotText       string `json:"botText"`
}

type ConversationDTO struct {
	Ownership                      string
	JID, Name, LastMessage, LastAt string
	Unread                         int
}

type MessageDTO struct {
	ID, Text, Timestamp                         string
	MediaType, MimeType, FileName, MediaDataURL string
	FromMe                                      bool
}

type CSVSummary struct {
	Path, FileName, PhoneField string
	Total, Consented           int
	HasMessage, HasConsent     bool
}

type BatchRequest struct {
	Path, Message  string
	ConfirmConsent bool
}

func NewApp(cfg config.Config, mgrs map[string]*session.Manager, registry *accounts.Registry, chats *chat.Store, capabilities *capability.Store, def flow.Definition, version string) *App {
	app := &App{cfg: cfg, mgr: mgrs[accounts.Operacao], mgrs: mgrs, accounts: registry, chats: chats, capabilities: capabilities, flowDef: def, version: version}
	// Initialize capabilities store to ensure file is created on first run
	_, _ = capabilities.Load()
	return app
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.eventsReady = true
	a.guards = map[string]*assistwa.Protection{}
	for id, mgr := range a.mgrs {
		accountID := id
		a.guards[id] = &assistwa.Protection{ID: id, Store: a.chats}
		mgr.Client.AddEventHandler(func(raw any) { a.handleEventAccount(accountID, raw) })
	}
	if err := a.restartHotelRuntime(); err != nil {
		a.emitActivity("Operação hoteleira", err.Error(), "error")
	} else {
		a.emitActivity("Operação hoteleira", "Motor operacional carregado no WhatsApp do Tino", "success")
	}
	a.emitStatus()
	for _, account := range a.accounts.List() {
		if !account.Enabled {
			continue
		}
		if mgr := a.mgrs[account.ID]; mgr != nil && mgr.Client.Store.ID != nil && !mgr.Client.IsLoggedIn() {
			go a.connectPersistedSession(account.ID)
		}
	}
	go a.updateLoop()
	go a.panelSyncLoop()
	go a.learningLoop()
}

// updateLoop checks at startup and then every 6 hours, so a Tino left open
// across a release still updates without needing a restart.
func (a *App) updateLoop() {
	a.checkForUpdate()
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.checkForUpdate()
		}
	}
}

func (a *App) checkForUpdate() {
	if _, err := a.runUpdateCheck(); err != nil {
		a.emitActivity("Atualização", err.Error(), "error")
	}
}

// CheckForUpdate is the manual "Buscar atualização" button: same flow as the
// automatic check, but it always answers what happened.
func (a *App) CheckForUpdate() (string, error) {
	return a.runUpdateCheck()
}

func (a *App) runUpdateCheck() (string, error) {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	downloaded, next, err := downloadUpdate(a.ctx, &http.Client{Timeout: 5 * time.Minute}, releaseAPI, a.version, filepath.Join(a.cfg.DataDir, "updates"))
	if err != nil {
		return "", err
	}
	if downloaded == "" {
		return "Você já está na versão mais recente (" + a.version + ")", nil
	}
	a.emitActivity("Atualização", "Instalando "+next+" e reiniciando o Tino", "info")
	if err = launchUpdateHelper(downloaded, executable); err != nil {
		return "", err
	}
	go func() {
		time.Sleep(800 * time.Millisecond)
		wailsRuntime.Quit(a.ctx)
	}()
	return "Atualização " + next + " baixada; o Tino vai reiniciar para instalar", nil
}

func (a *App) connectPersistedSession(accountID string) {
	mgr := a.mgrs[accountID]
	if mgr == nil {
		return
	}
	label := accountID
	if account, ok := a.accounts.Get(accountID); ok {
		label = account.Label
	}
	a.emitActivity("Conexão", "Reconectando a sessão salva da conta "+label, "info")
	if err := mgr.Connect(a.ctx, false); err != nil {
		a.emitActivity("Conexão", label+": "+err.Error(), "error")
		a.emitAccounts()
		return
	}
	a.emitActivity("Conexão", "Conta "+label+" reconectada automaticamente", "success")
	a.emitAccounts()
}

func (a *App) shutdown(context.Context) {
	a.hotelMu.Lock()
	a.hotel.Close()
	a.hotel = nil
	a.hotelMu.Unlock()
	_ = a.chats.Close()
	for _, mgr := range a.mgrs {
		_ = mgr.Close()
	}
}

func (a *App) GetStatus() StatusDTO {
	logged := a.mgr.Client.IsLoggedIn()
	saved := a.mgr.Client.Store.ID != nil
	text := "Não autenticada"
	if saved {
		text = "Sessão salva, desconectada"
	}
	if logged {
		text = "Conectada e autenticada"
	}
	a.hotelMu.Lock()
	ready := a.hotel != nil && a.botError == ""
	botText := "Motor de comandos carregado"
	if !ready {
		botText = "Motor de comandos indisponível: " + a.botError
	}
	a.hotelMu.Unlock()
	if !logged && ready {
		botText = "Motor carregado; conecte o WhatsApp para receber comandos"
	}
	return StatusDTO{Authenticated: logged, SessionSaved: saved, Text: text, Profile: a.cfg.Profile, Version: a.version, BotReady: ready, BotText: botText}
}

func (a *App) Connect() error {
	return a.ConnectAccount(accounts.Operacao)
}

func (a *App) ResetSession() error {
	return a.ResetAccountSession(accounts.Operacao)
}

func (a *App) ListChats(search string) ([]ConversationDTO, error) {
	return a.ListChatsAccount(accounts.Operacao, search)
}

func (a *App) ListChatsAccount(accountID, search string) ([]ConversationDTO, error) {
	mgr := a.mgrs[accountID]
	if mgr == nil {
		mgr = a.mgr
	}
	items, err := a.chats.ConversationsAccount(a.ctx, accountID, search)
	if err != nil {
		return nil, err
	}
	r, done, _ := a.operationalRuntime()
	defer done()
	out := make([]ConversationDTO, 0, len(items))
	for _, c := range items {
		name := c.Name
		ownership := ""
		if jid, parseErr := types.ParseJID(c.JID); parseErr == nil && jid.Server != types.GroupServer {
			if r != nil && r.services[accountID] != nil {
				ownership = r.services[accountID].StatusFor(a.ctx, jid)
			}
			if contact, contactErr := mgr.Client.Store.Contacts.GetContact(a.ctx, jid); contactErr == nil && contact.Found {
				for _, candidate := range []string{contact.BusinessName, contact.FullName, contact.PushName, contact.FirstName} {
					if strings.TrimSpace(candidate) != "" {
						name = strings.TrimSpace(candidate)
						break
					}
				}
			}
		}
		if name == "" {
			name = c.JID
		}
		out = append(out, ConversationDTO{Ownership: ownership, JID: c.JID, Name: name, LastMessage: c.LastMessage, LastAt: c.LastAt.Format(time.RFC3339), Unread: c.Unread})
	}
	return out, nil
}

func (a *App) GetMessages(jid string) ([]MessageDTO, error) {
	return a.GetMessagesAccount(accounts.Operacao, jid)
}

func (a *App) GetMessagesAccount(accountID, jid string) ([]MessageDTO, error) {
	if err := a.chats.MarkReadAccount(a.ctx, accountID, jid); err != nil {
		return nil, err
	}
	items, err := a.chats.MessagesAccount(a.ctx, accountID, jid, 300)
	if err != nil {
		return nil, err
	}
	out := make([]MessageDTO, 0, len(items))
	for _, m := range items {
		item := MessageDTO{ID: m.ID, Text: m.Text, Timestamp: m.Timestamp.Format(time.RFC3339), FromMe: m.FromMe, MediaType: m.MediaType, MimeType: m.MimeType, FileName: m.FileName}
		if m.MediaPath != "" {
			if data, readErr := os.ReadFile(m.MediaPath); readErr == nil && len(data) <= 25<<20 {
				mimeType := m.MimeType
				if mimeType == "" {
					mimeType = http.DetectContentType(data)
				}
				item.MediaDataURL = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (a *App) SendMessage(jidRaw, text string) error {
	return a.SendMessageAccount(accounts.Operacao, jidRaw, text)
}

func (a *App) SendMessageAccount(accountID, jidRaw, text string) error {
	mgr := a.mgrs[accountID]
	if mgr == nil {
		return errors.New("conta desconhecida: " + accountID)
	}
	if !mgr.Client.IsLoggedIn() {
		if err := mgr.ConnectWithQR(a.ctx, false, nil); err != nil {
			return err
		}
	}
	jid, err := types.ParseJID(jidRaw)
	if err != nil {
		return err
	}
	if jid.Server == types.GroupServer {
		return errors.New("em grupos, envie somente relatórios de quartos ou caixa pela área operacional")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("a mensagem está vazia")
	}
	if err := a.SetChatHuman(accountID, jidRaw, true); err != nil {
		return err
	}
	resp, err := mgr.Client.SendMessage(a.ctx, jid, &waE2E.Message{Conversation: proto.String(text)})
	if err != nil {
		return err
	}
	evt := &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: jid, IsFromMe: true, IsGroup: jid.Server == types.GroupServer}, ID: resp.ID, Timestamp: time.Now()}, Message: &waE2E.Message{Conversation: proto.String(text)}}
	if err := a.chats.SaveEventAccount(a.ctx, accountID, evt, false); err != nil {
		return err
	}
	wailsRuntime.EventsEmit(a.ctx, "chats:changed", map[string]string{"jid": jid.String(), "accountId": accountID})
	return nil
}

func (a *App) SendAttachment(jidRaw, caption string) error {
	return a.SendAttachmentAccount(accounts.Operacao, jidRaw, caption)
}
func (a *App) SendAttachmentAccount(accountID, jidRaw, caption string) error {
	mgr, err := a.managerFor(accountID)
	if err != nil {
		return err
	}
	if !mgr.Client.IsLoggedIn() {
		if err := mgr.ConnectWithQR(a.ctx, false, nil); err != nil {
			return err
		}
	}
	jid, err := types.ParseJID(jidRaw)
	if err != nil {
		return err
	}
	if jid.Server == types.GroupServer {
		return errors.New("o envio de anexos em grupos está bloqueado nesta tela")
	}
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{Title: "Selecionar imagem ou arquivo"})
	if err != nil || path == "" {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() > 25<<20 {
		return errors.New("o anexo excede o limite de 25 MB")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	mimeType := http.DetectContentType(data)
	mediaKind := whatsmeow.MediaDocument
	if strings.HasPrefix(mimeType, "image/") {
		mediaKind = whatsmeow.MediaImage
	}
	if strings.HasPrefix(mimeType, "video/") {
		mediaKind = whatsmeow.MediaVideo
	}
	if strings.HasPrefix(mimeType, "audio/") {
		mediaKind = whatsmeow.MediaAudio
	}
	uploaded, err := mgr.Client.Upload(a.ctx, data, mediaKind)
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	caption = strings.TrimSpace(caption)
	msg := &waE2E.Message{}
	switch mediaKind {
	case whatsmeow.MediaImage:
		msg.ImageMessage = &waE2E.ImageMessage{URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath), MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256, FileSHA256: uploaded.FileSHA256, FileLength: proto.Uint64(uploaded.FileLength), Mimetype: proto.String(mimeType), Caption: proto.String(caption)}
	case whatsmeow.MediaVideo:
		msg.VideoMessage = &waE2E.VideoMessage{URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath), MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256, FileSHA256: uploaded.FileSHA256, FileLength: proto.Uint64(uploaded.FileLength), Mimetype: proto.String(mimeType), Caption: proto.String(caption)}
	case whatsmeow.MediaAudio:
		msg.AudioMessage = &waE2E.AudioMessage{URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath), MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256, FileSHA256: uploaded.FileSHA256, FileLength: proto.Uint64(uploaded.FileLength), Mimetype: proto.String(mimeType)}
	default:
		msg.DocumentMessage = &waE2E.DocumentMessage{URL: proto.String(uploaded.URL), DirectPath: proto.String(uploaded.DirectPath), MediaKey: uploaded.MediaKey, FileEncSHA256: uploaded.FileEncSHA256, FileSHA256: uploaded.FileSHA256, FileLength: proto.Uint64(uploaded.FileLength), Mimetype: proto.String(mimeType), FileName: proto.String(name), Title: proto.String(name), Caption: proto.String(caption)}
	}
	if err := a.SetChatHuman(accountID, jidRaw, true); err != nil {
		return err
	}
	resp, err := mgr.Client.SendMessage(a.ctx, jid, msg)
	if err != nil {
		return err
	}
	evt := &events.Message{Info: types.MessageInfo{MessageSource: types.MessageSource{Chat: jid, IsFromMe: true}, ID: resp.ID, Timestamp: time.Now()}, Message: msg}
	if err = a.chats.SaveEventAccount(a.ctx, accountID, evt, false); err != nil {
		return err
	}
	stored, err := a.persistMedia(string(resp.ID), filepath.Ext(name), data)
	if err == nil {
		_ = a.chats.SaveMediaPath(a.ctx, string(resp.ID), stored)
	}
	wailsRuntime.EventsEmit(a.ctx, "chats:changed", map[string]string{"jid": jid.String()})
	return nil
}

func (a *App) persistMedia(id, ext string, data []byte) (string, error) {
	if len(data) > 25<<20 {
		return "", errors.New("mídia excede o limite de 25 MB")
	}
	dir := filepath.Join(a.cfg.DataDir, "chat-media")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	clean := strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(id)
	path := filepath.Join(dir, clean+ext)
	return path, os.WriteFile(path, data, 0600)
}

func (a *App) cacheMessageMedia(accountID string, evt *events.Message) {
	if evt == nil || evt.Message == nil {
		return
	}
	var media whatsmeow.DownloadableMessage
	ext := ""
	switch {
	case evt.Message.GetImageMessage() != nil:
		media = evt.Message.GetImageMessage()
		ext = ".jpg"
	case evt.Message.GetVideoMessage() != nil:
		media = evt.Message.GetVideoMessage()
		ext = ".mp4"
	case evt.Message.GetAudioMessage() != nil:
		media = evt.Message.GetAudioMessage()
		ext = ".ogg"
	case evt.Message.GetDocumentMessage() != nil:
		media = evt.Message.GetDocumentMessage()
		ext = filepath.Ext(evt.Message.GetDocumentMessage().GetFileName())
	case evt.Message.GetStickerMessage() != nil:
		media = evt.Message.GetStickerMessage()
		ext = ".webp"
	}
	if media == nil {
		return
	}
	mgr := a.mgrs[accountID]
	if mgr == nil {
		mgr = a.mgr
	}
	data, err := mgr.Client.Download(context.Background(), media)
	if err != nil {
		return
	}
	path, err := a.persistMedia(string(evt.Info.ID), ext, data)
	if err == nil {
		_ = a.chats.SaveMediaPath(context.Background(), accountID+":"+string(evt.Info.ID), path)
		wailsRuntime.EventsEmit(a.ctx, "chats:changed", map[string]string{"jid": evt.Info.Chat.String(), "accountId": accountID})
	}
}

func (a *App) ChooseCSV() (CSVSummary, error) {
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{Title: "Selecionar lista CSV", Filters: []wailsRuntime.FileFilter{{DisplayName: "Arquivos CSV", Pattern: "*.csv"}}})
	if err != nil || path == "" {
		return CSVSummary{}, err
	}
	parsed, err := batch.LoadCSVFlexible(path)
	if err != nil {
		return CSVSummary{}, err
	}
	approved := 0
	for _, item := range parsed.Items {
		if item.Consented {
			approved++
		}
	}
	return CSVSummary{Path: path, FileName: filepath.Base(path), PhoneField: parsed.PhoneField, Total: len(parsed.Items), Consented: approved, HasMessage: parsed.HasMessage, HasConsent: parsed.HasConsent}, nil
}

func (a *App) RunBatch(req BatchRequest) error {
	if err := a.requireCapability("notifications"); err != nil {
		return err
	}
	if err := a.ensureConnected(); err != nil {
		return err
	}
	parsed, err := batch.LoadCSVFlexible(req.Path)
	if err != nil {
		return err
	}
	for i := range parsed.Items {
		if strings.TrimSpace(parsed.Items[i].Message) == "" {
			parsed.Items[i].Message = strings.TrimSpace(req.Message)
		}
		if !parsed.HasConsent && req.ConfirmConsent {
			parsed.Items[i].Consented = true
		}
	}
	if !parsed.HasConsent && !req.ConfirmConsent {
		return errors.New("confirme o consentimento antes do envio")
	}
	p := batch.Processor{Client: a.mgr.Client, MinInterval: a.cfg.Batch.MinInterval, MaxInterval: a.cfg.Batch.MaxInterval, MaxPerRun: a.cfg.Batch.MaxPerRun}
	return p.Run(a.ctx, parsed.Items, func(result batch.Result) { wailsRuntime.EventsEmit(a.ctx, "batch:result", result) })
}

func (a *App) ExportAudit() (string, error) {
	if err := a.requireCapability("audit"); err != nil {
		return "", err
	}
	if err := a.ensureConnected(); err != nil {
		return "", err
	}
	snapshot, err := audit.Collect(a.ctx, a.mgr.Client)
	if err != nil {
		return "", err
	}
	dir := filepath.Join("exports", a.cfg.Profile)
	if err := audit.Write(snapshot, dir); err != nil {
		return "", err
	}
	a.emitActivity("Auditoria", fmt.Sprintf("%d contatos e %d grupos exportados", len(snapshot.Contacts), len(snapshot.Groups)), "success")
	return dir, nil
}

func (a *App) GetFlow() flow.Definition                         { return a.flowDef }
func (a *App) TestFlow(text string, def flow.Definition) string { return flow.Match(def, text) }
func (a *App) SaveFlow(def flow.Definition) error {
	if err := flow.SaveDefinition(a.cfg.Flow.RulesFile, def); err != nil {
		return err
	}
	a.flowDef = def
	return nil
}
func (a *App) StartFlow(def flow.Definition) error {
	if err := a.requireCapability("flow"); err != nil {
		return err
	}
	if err := a.ensureConnected(); err != nil {
		return err
	}
	if err := a.SaveFlow(def); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.flowStarted {
		a.mgr.Client.RemoveEventHandler(a.flowHandler)
		a.flowStarted = false
	}

	aiService, err := flow.ConfiguredAI(a.capabilities)
	if err != nil {
		return err
	}
	engine, err := flow.New(a.mgr.Client, def, aiService)
	if err != nil {
		return err
	}
	engine.ResolveAI = func() (*flow.AIService, error) { return flow.ConfiguredAI(a.capabilities) }
	engine.Allow = func(evt *events.Message) bool {
		if a.requireCapability("flow") != nil {
			return false
		}
		a.hotelMu.Lock()
		defer a.hotelMu.Unlock()
		return a.hotel != nil && a.hotel.service.AllowsFlow(evt)
	}
	a.flowHandler = a.mgr.Client.AddEventHandler(engine.Handle)
	a.flowStarted = true
	a.emitActivity("Flow Builder", "Atendimento automático ativado", "success")
	return nil
}

func (a *App) GetCapabilities() (capability.Settings, error) { return a.capabilities.Load() }
func (a *App) SaveCapabilities(settings capability.Settings) error {
	seenOperators := map[string]bool{}
	for i, raw := range settings.Operators {
		number := digitsOnly(raw)
		if len(number) < 10 || len(number) > 15 {
			return fmt.Errorf("operador %q precisa ter DDI e entre 10 e 15 dígitos", raw)
		}
		if seenOperators[number] {
			return fmt.Errorf("operador duplicado: %s", number)
		}
		seenOperators[number] = true
		settings.Operators[i] = number
	}
	known := map[string]bool{}
	for _, module := range settings.Modules {
		if !module.Available && module.Enabled {
			return fmt.Errorf("o recurso %q ainda não está disponível para ativação", module.Name)
		}
		known[module.ID] = module.Available
	}
	for _, role := range settings.Roles {
		for _, moduleID := range role.Modules {
			if !known[moduleID] {
				return fmt.Errorf("o perfil %q referencia um recurso indisponível", role.Name)
			}
		}
	}
	if err := a.capabilities.Save(settings); err != nil {
		return err
	}
	if a.ctx != nil {
		if err := a.restartHotelRuntime(); err != nil {
			return fmt.Errorf("configuração salva, mas o motor operacional não reiniciou: %w", err)
		}
	}
	return nil
}

func (a *App) restartHotelRuntime() error {
	a.hotelMu.Lock()
	defer a.hotelMu.Unlock()
	if a.hotel != nil {
		a.hotel.Close()
		a.hotel = nil
	}
	settings, err := a.capabilities.Load()
	if err != nil {
		a.botError = err.Error()
		return err
	}
	clients := map[string]*whatsmeow.Client{}
	for id, mgr := range a.mgrs {
		clients[id] = mgr.Client
	}
	runtime, err := openHotelRuntime(a.ctx, a.cfg.DataDir, a.version, settings, clients, a.accounts, a.guards, func(ctx context.Context, jid string) error {
		if err := a.chats.MarkUnread(ctx, jid); err != nil {
			return err
		}
		wailsRuntime.EventsEmit(a.ctx, "chats:changed", map[string]string{"jid": jid})
		return nil
	})
	if err != nil {
		a.botError = err.Error()
		return err
	}
	runtime.onPanelRefresh = func(ctx context.Context) error {
		_, err := a.syncPanelRooms(ctx)
		return err
	}
	runtime.onRoomDone = func(ctx context.Context, room int, by, consumption string) (string, error) {
		return a.releaseOrNotify(ctx, room, by, consumption)
	}
	for _, service := range runtime.services {
		service.SetPanelRefresh(func(ctx context.Context) error {
			_, err := a.syncPanelRooms(ctx)
			return err
		})
		service.SetScenarioDiff(a.scenarioDiff)
		service.SetCashSheet(a.cashSheet)
	}
	a.hotel = runtime
	a.botError = ""
	return nil
}

func digitsOnly(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (a *App) ChooseWorkspace() (string, error) {
	path, err := wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{Title: "Escolha a pasta autorizada"})
	if err != nil || path == "" {
		return path, err
	}
	settings, err := a.capabilities.Load()
	if err != nil {
		return "", err
	}
	settings.WorkspaceRoot = filepath.Clean(path)
	if err := a.capabilities.Save(settings); err != nil {
		return "", err
	}
	return settings.WorkspaceRoot, nil
}

func (a *App) ensureConnected() error {
	if a.mgr.Client.IsLoggedIn() {
		return nil
	}
	return a.mgr.ConnectWithQR(a.ctx, false, nil)
}

func (a *App) requireCapability(id string) error {
	settings, err := a.capabilities.Load()
	if err != nil {
		return fmt.Errorf("carregar configuração de recursos: %w", err)
	}
	for _, module := range settings.Modules {
		if module.ID == id {
			if module.Available && module.Enabled {
				return nil
			}
			return fmt.Errorf("o recurso %q está desativado na Central de recursos", module.Name)
		}
	}
	return fmt.Errorf("recurso desconhecido: %s", id)
}

func (a *App) emitStatus() {
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "session:status", a.GetStatus())
	}
}
func (a *App) emitActivity(title, message, level string) {
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "activity", map[string]string{"title": title, "message": message, "level": level, "at": time.Now().Format(time.RFC3339)})
	}
}

func (a *App) handleEvent(raw any) { a.handleEventAccount(accounts.Operacao, raw) }

func (a *App) handleEventAccount(accountID string, raw any) {
	switch evt := raw.(type) {
	case *events.Message:
		if !chat.IsPrivateChat(evt.Info.Chat.String()) {
			return
		}
		if err := a.chats.SaveEventAccount(context.Background(), accountID, evt, true); err == nil {
			wailsRuntime.EventsEmit(a.ctx, "chats:changed", map[string]string{"jid": evt.Info.Chat.String()})
			go a.cacheMessageMedia(accountID, evt)
		}
	case *events.ChatPresence:
		wailsRuntime.EventsEmit(a.ctx, "chats:presence", map[string]string{"jid": evt.Chat.String(), "state": string(evt.State), "media": string(evt.Media)})
	case *events.HistorySync:
		guard := a.guards[accountID]
		guard.Importing.Add(1)
		go func() { defer guard.Importing.Add(-1); a.importHistory(accountID, evt) }()
	case *events.Connected:
		a.emitStatus()
	case *events.Disconnected:
		a.emitStatus()
	case *events.LoggedOut:
		a.emitActivity("Sessão", "O WhatsApp desconectou este dispositivo", "error")
		a.emitStatus()
	case *events.ConnectFailure:
		a.emitActivity("Sessão", "Falha ao autenticar a sessão", "error")
		a.emitStatus()
	}
}

func (a *App) importHistory(accountID string, evt *events.HistorySync) {
	if evt == nil || evt.Data == nil {
		return
	}
	count := 0
	for _, conv := range evt.Data.GetConversations() {
		jid, err := types.ParseJID(conv.GetID())
		if err != nil {
			continue
		}
		name := strings.TrimSpace(conv.GetDisplayName())
		if name == "" {
			name = strings.TrimSpace(conv.GetName())
		}
		for _, item := range conv.GetMessages() {
			parsed, err := a.mgrs[accountID].Client.ParseWebMessage(jid, item.GetMessage())
			if err != nil {
				continue
			}
			parsed.UnwrapRaw()
			if a.chats.SaveEventAccount(context.Background(), accountID, parsed, false) == nil {
				count++
			} else {
				a.guards[accountID].Failed.Store(true)
			}
		}
		_ = a.chats.UpdateNameAccount(context.Background(), accountID, jid.String(), name)
	}
	a.emitActivity("Sincronização", fmt.Sprintf("%d mensagens processadas", count), "success")
	wailsRuntime.EventsEmit(a.ctx, "chats:changed")
}

func (a *App) SetChatHuman(accountID, jidRaw string, human bool) error {
	jid, err := types.ParseJID(jidRaw)
	if err != nil {
		return err
	}
	r, done, err := a.operationalRuntime()
	if err != nil {
		return err
	}
	defer done()
	svc := r.services[accountID]
	if svc == nil {
		return errors.New("conta indisponível")
	}
	return svc.SetHuman(a.ctx, jid, human)
}

func (a *App) ProtectionPreview() (string, error) {
	r, done, err := a.operationalRuntime()
	if err != nil {
		return "", err
	}
	defer done()
	summary := ""
	for _, account := range a.accounts.List() {
		svc := r.services[account.ID]
		if svc == nil || !account.Enabled || !account.Can(accounts.CapGuestService) {
			continue
		}
		n, err := svc.Snapshot(a.ctx, time.Now(), false)
		if err != nil {
			return "", err
		}
		summary += fmt.Sprintf("%s • %d com mensagens pendentes, %d outras com atividade hoje e %d com envio anterior nas últimas 24 h.\n", account.Label, n.Pending, n.Today, n.Recent)
		if !a.guards[account.ID].Ready() {
			summary += "Aguardando sincronização do WhatsApp.\n"
		}
	}
	return summary, nil
}

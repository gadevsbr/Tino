package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	waLog "go.mau.fi/whatsmeow/util/log"
	_ "modernc.org/sqlite"
)

type Manager struct {
	Client *whatsmeow.Client
	store  *sqlstore.Container
	logger waLog.Logger
	once   sync.Once
	// connectMu serializes ConnectWithQR so a double click, the automatic
	// reconnect at startup and a manual pairing never drive the same
	// whatsmeow client at the same time.
	connectMu sync.Mutex
}

// MigrateProfileSession renames the legacy single-account session file
// (sessions/<profile>.db) to the account session file
// (sessions/<accountID>.db), including WAL sidecars, so the already paired
// number keeps working without a new QR scan. It is a no-op when the account
// file already exists or there is no legacy file. Returns whether it moved.
func MigrateProfileSession(dataDir, profile, accountID string) (bool, error) {
	if profile == accountID {
		return false, nil
	}
	dir := filepath.Join(dataDir, "sessions")
	target := filepath.Join(dir, accountID+".db")
	if _, err := os.Stat(target); err == nil {
		return false, nil
	}
	source := filepath.Join(dir, profile+".db")
	if _, err := os.Stat(source); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		from, to := source+suffix, target+suffix
		if _, err := os.Stat(from); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := os.Rename(from, to); err != nil {
			return false, fmt.Errorf("migrar sessão %s para %s: %w", profile, accountID, err)
		}
	}
	return true, nil
}

func Open(ctx context.Context, dataDir, profile string, debug bool) (*Manager, error) {
	if strings.ContainsAny(profile, `\\/:*?"<>|`) || profile == "." || profile == ".." {
		return nil, errors.New("nome de perfil inválido")
	}
	dir := filepath.Join(dataDir, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("criar diretório de sessão: %w", err)
	}
	dbPath := filepath.Join(dir, profile+".db")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	container := sqlstore.NewWithDB(db, "sqlite3", waLog.Noop)
	if err := container.Upgrade(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrar armazenamento whatsmeow: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		return nil, fmt.Errorf("carregar dispositivo: %w", err)
	}
	level := "INFO"
	if debug {
		level = "DEBUG"
	}
	logger := waLog.Stdout("WhatsApp", level, true)
	client := whatsmeow.NewClient(device, logger)
	client.EnableAutoReconnect = true
	return &Manager{Client: client, store: container, logger: logger}, nil
}

func (m *Manager) Connect(ctx context.Context, showQR bool) error {
	return m.ConnectWithQR(ctx, showQR, func(content string) error {
		printQR(content)
		return nil
	})
}

// refreshWAVersion asks WhatsApp Web for its current client version and
// adopts it when newer than the one compiled into whatsmeow. WhatsApp
// rejects pairing and reconnects from stale versions with a 405
// (err-client-outdated), which is exactly what a months-old library build
// hits; fetching the live version first keeps an old Tino build pairable.
// Best effort: any failure keeps the compiled-in version.
func (m *Manager) refreshWAVersion(ctx context.Context) {
	fetchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	latest, err := whatsmeow.GetLatestVersion(fetchCtx, &http.Client{Timeout: 10 * time.Second})
	if err != nil {
		m.logger.Warnf("não foi possível buscar a versão atual do WhatsApp Web: %v", err)
		return
	}
	if latest != nil && store.GetWAVersion().LessThan(*latest) {
		m.logger.Infof("atualizando versão do cliente WhatsApp Web: %s -> %s", store.GetWAVersion(), *latest)
		store.SetWAVersion(*latest)
	}
}

// ConnectWithQR connects a persisted session or pairs a new one. onQR is called
// whenever WhatsApp rotates the pairing code, allowing CLI and GUI frontends to
// render it without duplicating session logic.
func (m *Manager) ConnectWithQR(ctx context.Context, showQR bool, onQR func(string) error) error {
	if !m.connectMu.TryLock() {
		return errors.New("conexão já em andamento; aguarde o pareamento atual terminar")
	}
	defer m.connectMu.Unlock()
	m.refreshWAVersion(ctx)
	if m.Client.Store.ID != nil {
		if m.Client.IsLoggedIn() {
			return nil
		}
		if !m.Client.IsConnected() {
			if err := m.Client.Connect(); err != nil {
				return fmt.Errorf("conectar sessão persistida: %w", err)
			}
		}
		if !m.Client.WaitForConnection(20 * time.Second) {
			m.Client.Disconnect()
			return errors.New("a sessão salva não foi autenticada; o vínculo pode ter sido removido no celular. Use 'Gerar novo QR Code' para conectar novamente")
		}
		return nil
	}
	if !showQR {
		return errors.New("sessão não autenticada; execute login")
	}
	qrChan, err := m.Client.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("iniciar pareamento QR: %w", err)
	}
	if err := m.Client.Connect(); err != nil {
		return fmt.Errorf("conectar para pareamento: %w", err)
	}
	lastEvent := ""
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case item, ok := <-qrChan:
			if !ok {
				// whatsmeow closes the channel right after the final item,
				// which the switch below already handled. Reaching this
				// point means the channel ended without a final item, or
				// the pairing succeeded concurrently.
				if m.Client.IsLoggedIn() || m.Client.Store.ID != nil {
					return nil
				}
				if lastEvent != "" {
					return fmt.Errorf("canal QR encerrado antes da autenticação (último evento: %s)", lastEvent)
				}
				return errors.New("canal QR encerrado antes da autenticação")
			}
			if item.Event != "code" {
				lastEvent = item.Event
				m.logger.Warnf("QR pairing event: %s", item.Event)
			}
			switch item.Event {
			case "code":
				if onQR != nil {
					if err := onQR(item.Code); err != nil {
						return fmt.Errorf("renderizar QR: %w", err)
					}
				}
			case "success":
				if !m.Client.WaitForConnection(60 * time.Second) {
					// WhatsApp persists the device before the initial history sync is
					// necessarily complete. Keep the live connection running: the
					// Connected event will update the UI as soon as sync finishes.
					if m.Client.Store.ID != nil {
						return nil
					}
					return errors.New("o QR foi aceito, mas a credencial não foi persistida")
				}
				return nil
			case "timeout":
				return errors.New("QR expirou; execute login novamente")
			default:
				if err, final := pairingFailure(item); final {
					return err
				}
				// Non-final events (for example passkey pairing steps the
				// UI cannot confirm yet) keep the loop waiting for the
				// next code or the final item.
			}
		}
	}
}

// pairingFailure translates a whatsmeow QR channel item into the error the
// operator should see. The second result reports whether the item ends the
// pairing: whatsmeow emits one final item and then closes the channel, and
// several final items carry no Error, so treating only items with an Error
// as failures used to discard the real cause and surface a generic
// "canal QR encerrado" on the next read.
func pairingFailure(item whatsmeow.QRChannelItem) (error, bool) {
	switch item.Event {
	case "err-unexpected-state":
		// Connected, ConnectFailure, LoggedOut or TemporaryBan arrived
		// while pairing, so WhatsApp tore the pairing down.
		return errors.New("o WhatsApp encerrou o pareamento antes da autenticação (sessão desconectada, falha de conexão ou restrição temporária da conta); use 'Gerar novo QR Code' e tente novamente"), true
	case "err-client-outdated":
		return errors.New("o WhatsApp recusou o pareamento porque o cliente está desatualizado; atualize o Tino e tente novamente"), true
	case "err-scanned-without-multidevice":
		return errors.New("o QR foi escaneado sem o modo multidispositivo; abra 'Dispositivos conectados' no celular e tente novamente"), true
	case "passkey-request", "passkey-confirmation":
		return nil, false
	default:
		if item.Error != nil {
			return fmt.Errorf("pareamento (%s): %w", item.Event, item.Error), true
		}
		return fmt.Errorf("pareamento encerrado pelo WhatsApp (%s); use 'Gerar novo QR Code' e tente novamente", item.Event), true
	}
}

// ResetLocalSession removes only the local WhatsApp credentials and prepares a
// fresh client for a new QR pairing. Application data such as chat history is
// intentionally preserved.
func (m *Manager) ResetLocalSession(ctx context.Context) error {
	m.Client.Disconnect()
	if m.Client.Store.ID != nil {
		if err := m.Client.Store.Delete(ctx); err != nil {
			return fmt.Errorf("remover sessão local: %w", err)
		}
	}
	client := whatsmeow.NewClient(m.store.NewDevice(), m.logger)
	client.EnableAutoReconnect = true
	m.Client = client
	return nil
}

func printQR(content string) {
	code, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		fmt.Println("QR recebido, mas não foi possível renderizá-lo:", err)
		return
	}
	fmt.Println("Escaneie em WhatsApp > Dispositivos conectados:")
	bitmap := code.Bitmap()
	for y := 0; y < len(bitmap); y += 2 {
		var line strings.Builder
		for x := range bitmap[y] {
			top := bitmap[y][x]
			bottom := y+1 < len(bitmap) && bitmap[y+1][x]
			switch {
			case top && bottom:
				line.WriteRune('█')
			case top:
				line.WriteRune('▀')
			case bottom:
				line.WriteRune('▄')
			default:
				line.WriteRune(' ')
			}
		}
		fmt.Println(line.String())
	}
}

func (m *Manager) Close() error {
	var err error
	m.once.Do(func() { m.Client.Disconnect(); err = m.store.Close() })
	return err
}

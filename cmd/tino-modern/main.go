package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gadevsbr/tino/internal/accounts"
	"github.com/gadevsbr/tino/internal/capability"
	"github.com/gadevsbr/tino/internal/chat"
	"github.com/gadevsbr/tino/internal/config"
	"github.com/gadevsbr/tino/internal/flow"
	"github.com/gadevsbr/tino/internal/session"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

var version = "dev"

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--apply-update" {
		if err := applyUpdate(os.Args[1:]); err != nil {
			fatal(err)
		}
		return
	}
	executable, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	base := filepath.Dir(executable)
	if _, err := os.Stat(filepath.Join(base, "config", "config.yaml")); errors.Is(err, os.ErrNotExist) {
		parent := filepath.Dir(base)
		if _, parentErr := os.Stat(filepath.Join(parent, "config", "config.yaml")); parentErr == nil {
			base = parent
		}
	}
	cfg, err := config.LoadDesktop(base)
	if err != nil {
		fatal(err)
	}
	ctx := context.Background()
	registry, err := accounts.Open(filepath.Join(cfg.DataDir, "whatsapp-accounts.json"))
	if err != nil {
		fatal(err)
	}
	// The already paired number becomes the Operação account, without a new
	// QR scan; Comercial starts empty and pairs a new number from the UI.
	if _, err := session.MigrateProfileSession(cfg.DataDir, cfg.Profile, accounts.Operacao); err != nil {
		fatal(err)
	}
	mgrs := map[string]*session.Manager{}
	for _, account := range registry.List() {
		mgr, err := session.Open(ctx, cfg.DataDir, account.ID, false)
		if err != nil {
			fatal(err)
		}
		mgrs[account.ID] = mgr
		if mgr.Client.Store.ID != nil {
			_ = registry.SetPhone(account.ID, mgr.Client.Store.ID.User)
		}
	}
	chatStore, err := chat.Open(filepath.Join(cfg.DataDir, "chats-"+cfg.Profile+".db"))
	if err != nil {
		for _, mgr := range mgrs {
			_ = mgr.Close()
		}
		fatal(err)
	}
	flowDef, err := flow.LoadDefinition(cfg.Flow.RulesFile)
	if err != nil {
		flowDef = flow.Definition{DefaultReply: "Obrigado pela mensagem. Em breve continuaremos o atendimento."}
	}
	app := NewApp(cfg, mgrs, registry, chatStore, capability.NewStore(filepath.Join(cfg.DataDir, "capabilities.json")), flowDef, version)
	err = wails.Run(&options.App{
		Title:            "Tino • Central de Comunicação",
		Width:            1366,
		Height:           820,
		MinWidth:         1080,
		MinHeight:        700,
		Frameless:        false,
		DisableResize:    false,
		BackgroundColour: &options.RGBA{R: 247, G: 248, B: 250, A: 1},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.SystemDefault,
		},
	})
	if err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	_, _ = fmt.Fprintln(os.Stderr, "Tino:", err)
	os.Exit(1)
}

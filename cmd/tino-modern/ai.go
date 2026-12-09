package main

import (
	"fmt"
	"path/filepath"

	"github.com/gadevsbr/tino/internal/assistente/guestai"
	"github.com/gadevsbr/tino/internal/flow"
	"strings"
)

type AIStatusDTO struct {
	CommercialCalls uint64 `json:"commercialCalls"`
	Endpoint        string `json:"endpoint"`
	Ready           bool   `json:"ready"`
	Model           string `json:"model"`
	GroqEnabled     bool   `json:"groqEnabled"`
	GroqKeySet      bool   `json:"groqKeySet"`
	GroqModel       string `json:"groqModel"`
}

func (a *App) GetAIStatus() (AIStatusDTO, error) {
	cfg, err := a.capabilities.GetAIConfig()
	if err != nil {
		return AIStatusDTO{}, err
	}
	token, _ := a.capabilities.AIToken()
	groq, _ := a.groqStore().Public(a.ctx)
	cloudflareReady := cfg.Endpoint != "" && token != ""
	return AIStatusDTO{Endpoint: cfg.Endpoint, Ready: cloudflareReady || (groq.Enabled && groq.KeySet), Model: "Cloudflare + Groq com fallback seguro", CommercialCalls: flow.CommercialAICalls.Load(), GroqEnabled: groq.Enabled, GroqKeySet: groq.KeySet, GroqModel: groq.Model}, nil
}

func (a *App) groqStore() *guestai.Store {
	return guestai.NewStore(filepath.Join(a.cfg.DataDir, "operations", "guest-ai-config.json"))
}

func (a *App) ConfigureGroq(enabled bool, model, apiKey string) error {
	store := a.groqStore()
	if err := store.Save(a.ctx, guestai.PublicConfig{Enabled: enabled, Model: model, APIKey: apiKey}); err != nil {
		return err
	}
	if enabled {
		if err := guestai.NewClient(store).Test(a.ctx); err != nil {
			return fmt.Errorf("teste Groq: %w", err)
		}
	}
	return nil
}

func (a *App) ConfigureAI(endpoint, token string) error {
	endpoint = flow.NormalizeAIEndpoint(endpoint)
	if token == "" {
		previous, err := a.capabilities.GetAIConfig()
		if err != nil {
			return err
		}
		if previous.Endpoint != endpoint {
			return fmt.Errorf("informe uma nova chave ao trocar o serviço de IA")
		}
		token, _ = a.capabilities.AIToken()
	}
	token = strings.TrimSpace(token)
	service, err := flow.NewAIService(endpoint, token)
	if err != nil {
		return err
	}
	if _, err := service.Generate("Responda apenas: conexão funcionando."); err != nil {
		return fmt.Errorf("teste de conexão: %w", err)
	}
	settings, err := a.capabilities.Load()
	if err != nil {
		return err
	}
	if err := a.capabilities.SaveAIToken(token); err != nil {
		return err
	}
	settings.AIConfig.Endpoint = endpoint
	for i := range settings.Modules {
		if settings.Modules[i].ID == "ai" {
			settings.Modules[i].Enabled = true
		}
	}
	return a.capabilities.Save(settings)
}

func (a *App) TestAI(text string) (string, error) {
	if err := a.requireCapability("ai"); err != nil {
		return "", err
	}
	service, err := flow.ConfiguredAI(a.capabilities)
	if err != nil {
		return "", err
	}
	if service == nil {
		return "", fmt.Errorf("ative a IA na Central de recursos")
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 8000 {
		return "", fmt.Errorf("informe uma mensagem de até 8000 bytes")
	}
	return service.Generate(text)
}

func (a *App) SuggestAIReply(jid string) (string, error) {
	if strings.HasSuffix(jid, "@g.us") {
		return "", fmt.Errorf("sugestões de IA disponíveis em conversas individuais")
	}
	messages, err := a.GetMessages(jid)
	if err != nil {
		return "", err
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if !messages[i].FromMe && strings.TrimSpace(messages[i].Text) != "" {
			return a.TestAI(messages[i].Text)
		}
	}
	return "", fmt.Errorf("nenhuma mensagem recebida para responder")
}

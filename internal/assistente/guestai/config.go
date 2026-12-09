package guestai

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const DefaultModel = "openai/gpt-oss-20b"

type Config struct {
	Enabled   bool   `json:"enabled"`
	Model     string `json:"model"`
	KeyCipher string `json:"key_cipher"`
}
type PublicConfig struct {
	Enabled bool   `json:"enabled"`
	KeySet  bool   `json:"keySet"`
	Model   string `json:"model"`
	APIKey  string `json:"apiKey,omitempty"`
}
type Store struct{ path string }

func NewStore(path string) *Store { return &Store{path: path} }

func (s *Store) Load(context.Context) (Config, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{Model: DefaultModel}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, err
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	return cfg, nil
}

func (s *Store) Save(ctx context.Context, public PublicConfig) error {
	cfg, err := s.Load(ctx)
	if err != nil {
		return err
	}
	public.Model = strings.TrimSpace(public.Model)
	if public.Model == "" || len(public.Model) > 120 {
		return errors.New("modelo Groq invÃ¡lido")
	}
	if strings.TrimSpace(public.APIKey) != "" {
		cfg.KeyCipher, err = protect(strings.TrimSpace(public.APIKey))
		if err != nil {
			return err
		}
	} else if public.Enabled && cfg.KeyCipher == "" {
		return errors.New("chave Groq obrigatÃ³ria")
	}
	cfg.Enabled, cfg.Model = public.Enabled, public.Model
	if err = os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, raw, 0o600)
}

func (s *Store) Public(ctx context.Context) (PublicConfig, error) {
	cfg, err := s.Load(ctx)
	return PublicConfig{Enabled: cfg.Enabled, KeySet: cfg.KeyCipher != "", Model: cfg.Model}, err
}

func (s *Store) Credentials(ctx context.Context) (Config, string, error) {
	cfg, err := s.Load(ctx)
	if err != nil || !cfg.Enabled {
		return cfg, "", err
	}
	key, err := unprotect(cfg.KeyCipher)
	return cfg, key, err
}

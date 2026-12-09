package guestai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
)

func TestConverseProtectsKeyRedactsPIIAndParsesDialogue(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "groq.json"))
	if err := store.Save(context.Background(), PublicConfig{Enabled: true, Model: DefaultModel, APIKey: "test-secret"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Fatal("chave Groq ausente")
		}
		var request chatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(request.Messages[1].Content, "5573999999999") || strings.Contains(request.Messages[1].Content, "hospede@example.com") {
			t.Fatal("PII enviada ao Groq")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"value\":\"1\",\"text\":\"\",\"understood\":true}"}}]}`))
	}))
	defer server.Close()
	client := NewClient(store)
	client.endpoint = server.URL
	answer, err := client.Converse(context.Background(), commercial.DialogueRequest{Task: "interpret", Step: "ROOM_COUNT", Message: "5573999999999 hospede@example.com quer um quarto"})
	if err != nil || !answer.Understood || answer.Value != "1" {
		t.Fatalf("answer=%+v err=%v", answer, err)
	}
}

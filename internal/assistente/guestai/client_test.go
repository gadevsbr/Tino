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
	"github.com/gadevsbr/tino/internal/assistente/hotelpolicy"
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

func TestGroqStay(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) != 2 || req.Messages[0].Content != commercial.StayPrompt+"\n"+hotelpolicy.Instructions {
			t.Error("invalid stay prompt")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"quartos\":[{\"adultos\":2,\"criancas\":1,\"idades\":[7]}]}"}}]}`))
	}))
	defer server.Close()
	c := Client{endpoint: server.URL, httpClient: server.Client()}
	a, e := c.converseWithKey(context.Background(), commercial.StayRequest("um casal e um filho de 7 anos"), DefaultModel, "test-secret")
	if e != nil || !a.Understood {
		t.Fatal(a, e)
	}
}

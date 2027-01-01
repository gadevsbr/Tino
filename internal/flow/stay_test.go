package flow

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
)

func TestStayUsesExistingWorkerAndRedacts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/reply" || !strings.Contains(string(data), "minha esposa") || strings.Contains(string(data), "hospede@") || strings.Contains(string(data), "5573999999999") {
			t.Error("unexpected stay request")
		}
		json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]string{"response": `{"quartos":[{"adultos":2,"criancas":1,"idades":[7]}]}`}})
	}))
	defer server.Close()
	ai := AIService{Endpoint: server.URL + "/reply", Client: server.Client(), Timeout: time.Second}
	ans, e := ai.Converse(context.Background(), commercial.StayRequest("eu, minha esposa e meu filho de 7 anos hospede@example.com 5573999999999"))
	if e != nil || !ans.Understood {
		t.Fatal(e, ans)
	}
}

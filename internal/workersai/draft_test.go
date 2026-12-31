package workersai

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRevise(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{200, `{"success":true,"result":{"response":" Olá! "}}`, "Olá!"},
		{200, `{"success":false}`, ""},
		{401, "private", ""},
		{200, "bad", ""},
	} {
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(r.Body)
			if r.Header.Get("Authorization") != "Bearer private" || !strings.Contains(string(b), "oi") || strings.Contains(string(b), "private") || r.URL.Path != "/client/v4/accounts/id/ai/run/"+model {
				t.Fatal("unexpected request")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		got, err := revise(context.Background(), client, "id", "private", "oi")
		if got != tc.want || (err == nil) != (tc.want != "") || err != nil && strings.Contains(err.Error(), "private") {
			t.Fatalf("got %q %v", got, err)
		}
	}
}
func TestMissingToken(t *testing.T) {
	t.Setenv("CLOUDFLARE_AI_TOKEN", "")
	if _, err := Revise(context.Background(), "oi"); err == nil {
		t.Fatal("missing token accepted")
	}
}

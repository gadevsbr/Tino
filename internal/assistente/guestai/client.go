package guestai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/commercial"
)

const groqEndpoint = "https://api.groq.com/openai/v1/chat/completions"

type Client struct {
	store      *Store
	httpClient *http.Client
	endpoint   string
}

func NewClient(store *Store) *Client {
	return &Client{store: store, endpoint: groqEndpoint, httpClient: &http.Client{Timeout: 15 * time.Second}}
}

var emailPattern = regexp.MustCompile(`(?i)\b[[:alnum:]._%+-]+@[[:alnum:].-]+\.[a-z]{2,}\b`)
var longNumberPattern = regexp.MustCompile(`\b\d{9,}\b`)

func redactPII(text string) string {
	return longNumberPattern.ReplaceAllString(emailPattern.ReplaceAllString(text, "[EMAIL]"), "[NUMERO_PROTEGIDO]")
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	Temperature    float64       `json:"temperature"`
	ResponseFormat struct {
		Type string `json:"type"`
	} `json:"response_format"`
}
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

const systemPrompt = `Voce auxilia o atendimento do Hotel Paraiso Tropical, sem tomar decisoes comerciais. Retorne apenas JSON: {"value":"","text":"","understood":true}. Para task interpret, extraia somente o valor pedido em step, respeitando options e DD/MM/AAAA; text deve ficar vazio. Para task phrase, preserve exatamente fatos do prompt, escreva uma resposta curta, natural e acolhedora em portugues brasileiro em text; value deve ficar vazio. Nunca invente preco, disponibilidade, desconto, politica, pagamento, PIX, confirmacao, reserva, datas, quantidades ou comodidades. Se nao entender, retorne understood false. Nao inclua nomes, telefone, email ou explicacoes.`

func (c *Client) Converse(ctx context.Context, request commercial.DialogueRequest) (commercial.DialogueAnswer, error) {
	if c == nil || c.store == nil {
		return commercial.DialogueAnswer{}, errors.New("Groq nÃ£o configurado")
	}
	cfg, key, err := c.store.Credentials(ctx)
	if err != nil || !cfg.Enabled || key == "" {
		return commercial.DialogueAnswer{}, errors.New("Groq desativado")
	}
	request.Message = redactPII(request.Message)
	rawRequest, err := json.Marshal(request)
	if err != nil {
		return commercial.DialogueAnswer{}, err
	}
	if len(rawRequest) > 12<<10 {
		return commercial.DialogueAnswer{}, errors.New("mensagem acima do limite Groq")
	}
	var body chatRequest
	body.Model, body.Temperature = cfg.Model, 0
	body.Messages = append(body.Messages, chatMessage{Role: "system", Content: systemPrompt}, chatMessage{Role: "user", Content: string(rawRequest)})
	body.ResponseFormat.Type = "json_object"
	encoded, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(encoded))
	if err != nil {
		return commercial.DialogueAnswer{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+key)
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return commercial.DialogueAnswer{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return commercial.DialogueAnswer{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return commercial.DialogueAnswer{}, fmt.Errorf("Groq indisponÃ­vel: HTTP %d", resp.StatusCode)
	}
	var envelope chatResponse
	if err = json.Unmarshal(raw, &envelope); err != nil || len(envelope.Choices) == 0 {
		return commercial.DialogueAnswer{}, errors.New("resposta Groq invÃ¡lida")
	}
	var answer commercial.DialogueAnswer
	if err = json.Unmarshal([]byte(envelope.Choices[0].Message.Content), &answer); err != nil {
		return answer, errors.New("JSON Groq invÃ¡lido")
	}
	answer.Value, answer.Text = strings.TrimSpace(answer.Value), strings.TrimSpace(answer.Text)
	if len([]rune(answer.Value)) > 120 || len([]rune(answer.Text)) > 650 {
		return commercial.DialogueAnswer{}, errors.New("resposta Groq acima do limite")
	}
	if request.Task == "interpret" && answer.Text != "" {
		return commercial.DialogueAnswer{}, errors.New("Groq retornou texto na interpretaÃ§Ã£o")
	}
	if request.Task == "phrase" && answer.Value != "" {
		return commercial.DialogueAnswer{}, errors.New("Groq retornou valor na redaÃ§Ã£o")
	}
	return answer, nil
}

func (c *Client) Test(ctx context.Context) error {
	answer, err := c.Converse(ctx, commercial.DialogueRequest{Task: "interpret", Step: "ROOM_COUNT", Message: "um quarto", Today: commercial.HotelToday()})
	if err != nil {
		return err
	}
	if !answer.Understood || answer.Value != "1" {
		return errors.New("Groq nÃ£o passou no teste de interpretaÃ§Ã£o")
	}
	return nil
}

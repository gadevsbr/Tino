package commercial

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/gadevsbr/tino/internal/assistente/utils"
)

const greeting = "Olá! Aqui é o Tino, assistente virtual do *setor de reservas do Hotel Paraíso Tropical*. Vou iniciar seu atendimento."
const menu = "Para agilizar seu orçamento, por favor, me informe:\n\n• As datas de *entrada* e *saída*\n• A *quantidade de quartos*\n• *Quantas pessoas* ficarão em cada quarto\n\nSe houver crianças, envie também a *idade de cada uma*."
const welcome = greeting + "\n\n" + menu

var greetings = regexp.MustCompile(`^(?:(?:o+i+e*|o+la+|alo+|opa|bom+ di+a+|boa+ (?:tarde+|noite+)|tudo (?:bem|bom|certo|joia)|como vai|td (?:bem|bom|b[mo])|bomdia|boatarde|boanoite|hello|hey|oi gente|oi pessoal) ?)+$`)
var humanRequest = regexp.MustCompile(`^(?:(?:oi|ola|bom dia|boa tarde|boa noite|por favor|quero|preciso|gostaria de|poderia|por gentileza|posso|pode me|me|com|de|um|uma|falar|chamar|chama|passar|passe|para|o|a) )*(?:atendente|atendimento humano|humano|recepcao|alguem|alguem da equipe|recepcionista|outros assuntos)(?: por favor)?$`)
var otherTopic = regexp.MustCompile(`\b(?:falar|conversar) sobre (?:um |uma )?(?:evento|reclamacao|reserva existente|minha reserva|outro assunto)\b`)
var guestDetails = regexp.MustCompile(`\b(?:(?:[0-9]+|um|uma|dois|duas|tres|quatro|cinco) (?:adultos?|quartos?|suites?|pessoas?|hospedes?)|(?:somos |so |um )casal|eu (?:e )?(?:minha|meu) (?:esposa|marido|mulher|companheiro|companheira)|(?:chego|entrada|saio|saida) (?:no )?dia [0-9]+|(?:um|uma|duas|dois|[0-9]+) criancas?)\b`)
var quoteWords = regexp.MustCompile(`\b(?:orcamento|cotacao|saber os valores|quais os valores|valor da diaria|valor da hospedagem|qual valor da diaria|quanto custa a diaria|tem vaga para hospedagem|tem quarto livre|valores das diarias|quanto fica a diaria|preco da diaria|quanto e a diaria|qual o valor da hospedagem|quero reservar|quero uma reserva)\b`)

// Opening is checked inside the guest's FIFO. Never combine replies to
// different quote fields, category selections or payment instructions.
func (s *Service) Opening(ctx context.Context, account, contact string) bool {
	st, err := s.load(ctx, account, contact)
	return err == nil && !st.Paused && (st.LastSeen.IsZero() || time.Since(st.LastSeen) >= 24*time.Hour || st.AwaitingChoice)
}
func hasGuestDetails(text string) bool {
	return utils.Normalize(text) == "casal" || guestDetails.MatchString(utils.Normalize(text))
}
func greetingOnly(text string) bool { return greetings.MatchString(utils.Normalize(text)) }
func WantsHuman(text string) bool {
	t := utils.Normalize(text)
	return humanRequest.MatchString(t) || otherTopic.MatchString(t)
}

func JoinOpening(parts []string) string {
	var body []string
	for _, part := range parts {
		if !greetingOnly(part) {
			body = append(body, strings.TrimSpace(part))
		}
	}
	if len(body) == 0 {
		return "oi"
	}
	return strings.Join(body, " ")
}

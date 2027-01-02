package commercial

import (
	"fmt"
	"strings"

	"github.com/gadevsbr/tino/internal/assistente/utils"
)

// Only quote facts backed by the rate contract or the current room.
func guestQuestion(message string, plan *QuotePlan, room int) string {
	text := utils.Normalize(message)
	switch {
	case strings.Contains(text, "piscina") || strings.Contains(text, "estacionamento") || strings.Contains(text, "aceita pet"):
		return "A recepção pode confirmar esse detalhe. Envie *atendente* se quiser falar com a equipe."
	case strings.Contains(text, "desconto"):
		return "Para verificar uma condição especial, envie *atendente*. Os preços da consulta seguem as tarifas disponíveis."
	case text == "vou pensar" || text == "vou ver e te aviso":
		return "Claro, fique à vontade. Se precisar de ajuda, é só chamar."
	}
	if plan == nil || room >= len(plan.Rooms) {
		return ""
	}
	if !strings.Contains(text, "caro") && !strings.Contains(text, "mais barat") && !strings.Contains(text, "mais economic") && !strings.Contains(text, "recomenda") {
		return ""
	}
	var best string
	var price int64
	for _, c := range plan.Rooms[room].Categories {
		if c.TotalCents > 0 && (price == 0 || c.TotalCents < price) {
			best = c.Name
			price = c.TotalCents
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf("Para o quarto %d, a opção de menor valor nesta consulta é %s, por %s no período. Quer escolher essa categoria ou comparar as outras?", room+1, best, formatBRL(price))
}

// An explicit edit before category selection invalidates the old prices.
func WantsCorrection(raw string) bool {
	if hasDatePair(raw) {
		return true
	}
	text := utils.Normalize(raw)
	for _, prefix := range []string{"corrigir", "alterar", "mudar", "trocar", "editar", "quero alterar", "quero mudar", "preciso mudar", "na verdade", "ajustar", "nova entrada", "nova saida"} {
		if text == prefix || strings.HasPrefix(text, prefix+" ") {
			return true
		}
	}
	return false
}

// Room names don't establish floor or accessibility. Only suggest an option
// from the current offer, and require an explicit choice before proceeding.
func roomPreference(raw string, room QuoteRoom) (string, string) {
	text := utils.Normalize(raw)
	if strings.Contains(text, "terreo") || strings.Contains(text, "parte de baixo") || strings.Contains(text, "andar de baixo") || strings.Contains(text, "sem escada") || strings.Contains(text, "acessivel") {
		return "A consulta não confirma se há suíte no térreo ou sem escadas. Vou chamar a equipe de reservas para verificar essa preferência para você.", "Verificar andar e acesso à suíte com o hóspede."
	}
	noBalcony := strings.Contains(text, "sem varanda") || strings.Contains(text, "sem sacada")
	simple := strings.Contains(text, "mais simples") || strings.Contains(text, "suite interna") || strings.Contains(text, "quarto interno")
	if !simple && !noBalcony || text == "suite interna" {
		return "", ""
	}
	for i, c := range room.Categories {
		if c.Key == "interna" {
			if noBalcony {
				return fmt.Sprintf("A *%s* aparece por %s no período. A consulta não confirma se é sem varanda. Vou chamar a equipe para conferir.", c.Name, formatBRL(c.TotalCents)), "Verificar suíte sem varanda."
			}
			return fmt.Sprintf("A opção mais simples nesta consulta é a *%s*, por %s no período. Se quiser essa categoria, responda *%d*.", c.Name, formatBRL(c.TotalCents), i+1), ""
		}
	}
	return "Para esse período e essa ocupação, a consulta só retornou as opções que enviei. Não apareceu uma categoria identificada como sem varanda. Quer consultar outras datas ou falar com um *atendente*?", ""
}

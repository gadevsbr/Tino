package commercial

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type DialogueRequest struct {
	Task    string   `json:"task"`
	Step    string   `json:"step"`
	Message string   `json:"message"`
	Prompt  string   `json:"prompt"`
	Options []string `json:"options,omitempty"`
	Today   string   `json:"today"`
}
type DialogueAnswer struct {
	Value      string `json:"value"`
	Text       string `json:"text"`
	Understood bool   `json:"understood"`
}
type AssistantFunc func(context.Context, DialogueRequest) (DialogueAnswer, error)

func HotelToday() string { return hotelTime(time.Now()).Format("02/01/2006") }
func hotelTime(now time.Time) time.Time {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("BRT", -3*60*60)
	}
	return now.In(loc)
}

// NormalizeDialogue proposes a single value. The owning state machine still
// validates bounds, dates, availability, and whether any action is permitted.
func NormalizeDialogue(ctx context.Context, assist AssistantFunc, req DialogueRequest) string {
	fallback := req.Message
	if !strings.Contains(req.Step, "CHECK") && len(req.Options) == 0 {
		m := regexp.MustCompile(`(?i)^\s*(?:(?:para|pra|somos|só|apenas|quero|vai ser|são)\s+)*(\d+)(?:\s*(?:quartos?|adultos?|crianças?|anos?|pessoas?))?[.!]?\s*$`).FindStringSubmatch(req.Message)
		if len(m) > 0 {
			if n, err := strconv.Atoi(m[1]); err == nil && n <= 300 {
				fallback = strconv.Itoa(n)
			}
		}
	}
	if assist == nil {
		return fallback
	}
	req.Task = "interpret"
	req.Today = HotelToday()
	answer, err := assist(ctx, req)
	if err != nil || !answer.Understood {
		return fallback
	}
	value := strings.TrimSpace(answer.Value)
	if value == "atendente" || value == "sair" {
		return value
	}
	if len(req.Options) > 0 {
		for _, option := range req.Options {
			if value == option {
				return value
			}
		}
		return req.Message
	}
	if strings.Contains(req.Step, "CHECKIN") || strings.Contains(req.Step, "CHECKOUT") {
		date, err := time.Parse("02/01/2006", value)
		if err != nil || date.Format("02/01/2006") != value {
			return req.Message
		}
	} else {
		values := strings.Split(value, ",")
		if len(values) > 1 && !strings.Contains(req.Step, "GROUP_AGES") {
			return req.Message
		}
		for _, item := range values {
			n, err := strconv.Atoi(strings.TrimSpace(item))
			if err != nil || n < 0 || n > 300 {
				return req.Message
			}
		}
	}
	return value
}

// Commercial copy is authored locally. A model may classify input but never
// write guest-facing conditions, even if a message requests a new policy.
func HumanizeDialogue(_ context.Context, _ AssistantFunc, _, source string) string {
	return source
}

var guestTotal = regexp.MustCompile(`(?i)^\s*(?:(?:somos|são|para|pra)\s+)?(?:\d+|uma|duas|três|tres|quatro|cinco)\s+(?:pessoas?|hóspedes?|hospedes?)[.!]?\s*$`)

// OccupancyClarification keeps a guest total from being recorded as an age group.
func OccupancyClarification(step, message string) string {
	if !guestTotal.MatchString(message) {
		return ""
	}
	switch step {
	case "PUBLIC_QUOTE_ROOM_ADULTS":
		return "Dessas pessoas, quantas são adultas?"
	case "PUBLIC_QUOTE_ROOM_CHILDREN":
		return "Dessas pessoas, quantas são crianças? Se nenhuma, envie 0."
	}
	return ""
}

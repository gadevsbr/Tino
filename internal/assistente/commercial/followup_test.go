package commercial

import (
	"context"
	"github.com/gadevsbr/tino/internal/assistente/omnibees"
	"testing"
	"time"
)

func TestQuoteReminders(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2027, 1, 5, 13, 0, 0, 0, time.FixedZone("hotel", -3*3600))
	for _, scenario := range []string{"sequence", "unconfirmed", "guest", "human", "attachment", "disabled", "expired", "stale", "race", "late"} {
		t.Run(scenario, func(t *testing.T) {
			s := fixture(t, func(context.Context, string, string, string) (QuoteReply, error) {
				return QuoteReply{Text: "Valores", Messages: []string{"Quarto"}, Categories: []omnibees.Category{{Name: "Apartamento", Key: "a"}}}, nil
			})
			configure(t, s, Config{Mode: Public})
			handle(t, s, "1", "oi", start.Add(-time.Minute))
			r := handle(t, s, "2", "orçamento", start)
			if r.SelectionPrompt == "" {
				t.Fatal(r)
			}
			if scenario != "unconfirmed" {
				if err := s.QuoteDelivered(ctx, "a", "guest", "2", "guest@s.whatsapp.net", start); err != nil {
					t.Fatal(err)
				}
			}
			var got []string
			run := func(offset time.Duration) {
				t.Helper()
				err := s.RunFollowups(ctx, "a", start.Add(offset), func(contact, chat, body string, current func() bool) error {
					if scenario == "race" {
						if err := s.CancelFollowup(ctx, "a", "guest"); err != nil {
							t.Fatal(err)
						}
					}
					if current() {
						got = append(got, body)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			switch scenario {
			case "sequence":
				run(59 * time.Minute)
				if len(got) != 0 {
					t.Fatal(got)
				}
				for _, h := range []int{1, 1, 6, 7, 19, 20, 21} {
					run(time.Duration(h) * time.Hour)
				}
				if len(got) != 3 {
					t.Fatal(got)
				}
				for i, x := range got {
					if x != followups[i].text {
						t.Fatal(got)
					}
				}
				return
			case "guest":
				handle(t, s, "3", "oi", start.Add(30*time.Minute))
			case "human":
				if err := s.SetOwner(ctx, "a", "guest", "human"); err != nil {
					t.Fatal(err)
				}
			case "attachment":
				if err := s.CancelFollowup(ctx, "a", "guest"); err != nil {
					t.Fatal(err)
				}
			case "disabled":
				configure(t, s, Config{Mode: Disabled})
			case "expired":
				run(24 * time.Hour)
			case "stale":
				configure(t, s, Config{Mode: Public})
			case "late":
				run(8 * time.Hour)
				if len(got) > 0 {
					t.Fatal(got)
				}
				run(20 * time.Hour)
				if len(got) != 1 || got[0] != followups[2].text {
					t.Fatal(got)
				}
				return
			}
			run(time.Hour)
			run(6 * time.Hour)
			run(20 * time.Hour)
			if len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

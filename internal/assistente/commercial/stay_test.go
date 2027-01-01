package commercial

import "testing"

func TestRejectUnusableStay(t *testing.T) {
	for _, s := range []string{
		`{}`, `{"entrada":"31/02/2099"}`, `{"entrada":"12/02/2099","saida":"11/02/2099"}`,
		`{"quartos":[{"adultos":4,"criancas":2}]}`,
		`{"quartos":[{"adultos":1,"criancas":1,"idades":[18]}]}`,
		`{"quartos":[{"adultos":1,"criancas":0,"idades":[2]}]}`,
		`{"quartos":[{"adultos":0,"criancas":1}]}`,
		`{"quartos":[{"adultos":1}],"confirmar":true}`,
		`{"quartos":[{"adultos":1}]}{}`,
	} {
		if a, e := StayAnswer(s); e == nil || a.Understood {
			t.Error(s)
		}
	}
}

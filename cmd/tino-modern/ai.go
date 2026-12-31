package main

import "github.com/gadevsbr/tino/internal/workersai"

func (a *App) ReviseDraft(draft string) (string, error) {
	return workersai.Revise(a.ctx, draft)
}

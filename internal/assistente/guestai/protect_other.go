//go:build !windows

package guestai

import "errors"

func protect(string) (string, error)   { return "", errors.New("proteÃ§Ã£o Groq requer Windows") }
func unprotect(string) (string, error) { return "", errors.New("proteÃ§Ã£o Groq requer Windows") }

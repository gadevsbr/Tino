package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
)

func TestPairingFailureSurfacesFinalEventsWithoutError(t *testing.T) {
	// Regression: whatsmeow closes the QR channel right after these final
	// items, which carry no Error. They used to be swallowed, and the next
	// read reported only "canal QR encerrado antes da autenticação".
	for _, event := range []string{
		"err-unexpected-state",
		"err-client-outdated",
		"err-scanned-without-multidevice",
	} {
		err, final := pairingFailure(whatsmeow.QRChannelItem{Event: event})
		if !final {
			t.Fatalf("%s: expected final pairing failure", event)
		}
		if err == nil || strings.Contains(err.Error(), "canal QR encerrado") {
			t.Fatalf("%s: expected cause-specific error, got %v", event, err)
		}
	}
}

func TestPairingFailureWrapsItemError(t *testing.T) {
	err, final := pairingFailure(whatsmeow.QRChannelItem{
		Event: "error",
		Error: errors.New("boom"),
	})
	if !final || err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected wrapped final error, got final=%v err=%v", final, err)
	}
}

func TestPairingFailureKeepsPasskeyStepsNonFinal(t *testing.T) {
	for _, event := range []string{"passkey-request", "passkey-confirmation"} {
		err, final := pairingFailure(whatsmeow.QRChannelItem{Event: event})
		if final || err != nil {
			t.Fatalf("%s: expected non-final step, got final=%v err=%v", event, final, err)
		}
	}
}

func TestPairingFailureUnknownEventIsFinal(t *testing.T) {
	err, final := pairingFailure(whatsmeow.QRChannelItem{Event: "err-something-new"})
	if !final || err == nil || !strings.Contains(err.Error(), "err-something-new") {
		t.Fatalf("expected final error naming the event, got final=%v err=%v", final, err)
	}
}

func TestMigrateProfileSession(t *testing.T) {
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions")
	if err := os.MkdirAll(sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"default.db", "default.db-wal"} {
		if err := os.WriteFile(filepath.Join(sessions, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	moved, err := MigrateProfileSession(dir, "default", "operacao")
	if err != nil || !moved {
		t.Fatalf("migração falhou: moved=%v err=%v", moved, err)
	}
	for _, name := range []string{"operacao.db", "operacao.db-wal"} {
		if _, err := os.Stat(filepath.Join(sessions, name)); err != nil {
			t.Fatalf("arquivo migrado ausente: %s", name)
		}
	}
	// Second run is a no-op and never overwrites the account session.
	if err := os.WriteFile(filepath.Join(sessions, "default.db"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	moved, err = MigrateProfileSession(dir, "default", "operacao")
	if err != nil || moved {
		t.Fatalf("segunda migração devia ser no-op: moved=%v err=%v", moved, err)
	}
	raw, _ := os.ReadFile(filepath.Join(sessions, "operacao.db"))
	if string(raw) != "x" {
		t.Fatal("sessão da conta foi sobrescrita")
	}
}

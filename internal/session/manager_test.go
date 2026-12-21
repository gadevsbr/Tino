package session

import (
	"errors"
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

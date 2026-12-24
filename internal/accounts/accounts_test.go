package accounts

import (
	"path/filepath"
	"testing"
)

func TestPresetsMatchDecisions(t *testing.T) {
	registry, err := Open(filepath.Join(t.TempDir(), "whatsapp-accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	comercial, _ := registry.Get(Comercial)
	operacao, _ := registry.Get(Operacao)
	if comercial.Enabled {
		t.Fatal("comercial deve nascer desligada")
	}
	if !operacao.Enabled {
		t.Fatal("operação deve nascer ligada")
	}
	if !comercial.Permissions[CapApprove] || operacao.Permissions[CapApprove] {
		t.Fatal("aprovação fica no comercial; operação só recebe cópia")
	}
	if comercial.Permissions[CapFinance] || !operacao.Permissions[CapFinance] {
		t.Fatal("financeiro só na operação")
	}
	if operacao.Permissions[CapAnswerUnknown] {
		t.Fatal("desconhecido na operação recebe silêncio")
	}
}

func TestPermissionsPersistAndAudit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "whatsapp-accounts.json")
	registry, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.SetEnabled(Comercial, true, "ui"); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetPermission(Comercial, CapFinance, true, "ui"); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetPermission(Comercial, "inventada", true, "ui"); err == nil {
		t.Fatal("permissão desconhecida deve falhar")
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	comercial, _ := reopened.Get(Comercial)
	if !comercial.Can(CapFinance) {
		t.Fatal("permissão alterada não persistiu")
	}
	if len(reopened.Audit()) != 2 {
		t.Fatalf("auditoria esperava 2 entradas, veio %d", len(reopened.Audit()))
	}
}

func TestSamePhoneOnBothAccountsRefused(t *testing.T) {
	registry, err := Open(filepath.Join(t.TempDir(), "whatsapp-accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.SetPhone(Operacao, "5573999990000"); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetPhone(Comercial, "5573999990000"); err == nil {
		t.Fatal("mesmo número nas duas contas deve ser recusado")
	}
	if err := registry.SetPhone(Comercial, "5573888880000"); err != nil {
		t.Fatal(err)
	}
}

func TestHomeAccountPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "whatsapp-accounts.json")
	registry, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if registry.HomeAccount() != "" {
		t.Fatal("home deve nascer automática")
	}
	if err := registry.SetHomeAccount(Operacao, "ui"); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetHomeAccount("inventada", "ui"); err == nil {
		t.Fatal("conta desconhecida deve falhar")
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.HomeAccount() != Operacao {
		t.Fatalf("home não persistiu: %q", reopened.HomeAccount())
	}
}

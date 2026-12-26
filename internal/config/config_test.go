package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/access"
)

var good = map[string]string{
	"BUDGET_SITE":             "https://budget.example.test",
	"BUDGET_ACCESS_TEAM":      "example.cloudflareaccess.com",
	"BUDGET_AUDIENCE_SITE":    strings.Repeat("a", 64),
	"BUDGET_AUDIENCE_CONNECT": strings.Repeat("b", 64),
	"BUDGET_AUDIENCE_MCP":     strings.Repeat("c", 64),
	"BUDGET_BANK_APPLICATION": "00000000-0000-4000-8000-000000000000",
}

var rsaKey = func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
}()

func pkcs8(key any) []byte {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		panic(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func keyFile(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bank-key.pem")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func env(changes map[string]string) func(string) string {
	settings := maps.Clone(good)
	maps.Copy(settings, changes)
	return func(name string) string { return settings[name] }
}

func TestEachSettingIsReadIntoItsOwnPlace(t *testing.T) {
	t.Parallel()
	c, err := load(env(nil), keyFile(t, pkcs8(rsaKey)))
	if err != nil {
		t.Fatal(err)
	}
	if c.Site != good["BUDGET_SITE"] || c.Team != good["BUDGET_ACCESS_TEAM"] || c.BankApplication != good["BUDGET_BANK_APPLICATION"] {
		t.Errorf("got %q, %q and %q", c.Site, c.Team, c.BankApplication)
	}
	want := map[access.Part]string{
		access.Site:    good["BUDGET_AUDIENCE_SITE"],
		access.Connect: good["BUDGET_AUDIENCE_CONNECT"],
		access.MCP:     good["BUDGET_AUDIENCE_MCP"],
	}
	if !maps.Equal(c.Audiences, want) {
		t.Errorf("the audience tags are %v", c.Audiences)
	}
	if !c.BankKey.Equal(rsaKey) {
		t.Error("the bank key is not the one in the file")
	}
}

func TestAWrongSettingIsNamedAndItsValueIsNot(t *testing.T) {
	t.Parallel()
	path := keyFile(t, pkcs8(rsaKey))
	for name, values := range map[string][]string{
		"BUDGET_SITE": {"", "budget.example.test", "http://budget.example.test", "https://budget.example.test/",
			"https://budget.example.test/week", "https://budget.example.test?a=b", "https://alex@budget.example.test",
			"https://Budget.example.test", "https://", "https://:443", "https://budget.example.test "},
		"BUDGET_ACCESS_TEAM": {"", "example", "https://example.cloudflareaccess.com", "example.cloudflareaccess.com/",
			"example.cloudflareaccess.com.example.test", "cloudflareaccess.com", "example.cloudflareaccess.com\n"},
		"BUDGET_AUDIENCE_SITE":    {"", "abc", strings.Repeat("g", 64), strings.Repeat("a", 65), strings.Repeat("a", 64) + "\n"},
		"BUDGET_AUDIENCE_CONNECT": {"", "abc"},
		"BUDGET_AUDIENCE_MCP":     {"", "abc"},
		"BUDGET_BANK_APPLICATION": {"", "my-application", "00000000-0000-4000-8000-000000000000.pem"},
	} {
		for _, value := range values {
			c, err := load(env(map[string]string{name: value}), path)
			if err == nil {
				t.Errorf("%s=%q was accepted", name, value)
				continue
			}
			if !strings.HasPrefix(err.Error(), name+" ") || strings.Contains(err.Error(), "\n") {
				t.Errorf("%s=%q: the error is not about that setting alone: %v", name, value, err)
			}
			if strings.HasPrefix(name, "BUDGET_AUDIENCE") && len(value) > 60 && strings.Contains(err.Error(), value) {
				t.Errorf("the error repeats the value of %s: %v", name, err)
			}
			if c.BankKey != nil {
				t.Errorf("%s=%q: a config came back with the error", name, value)
			}
		}
	}
}

func TestTwoPartsMayNotShareAnAudienceTag(t *testing.T) {
	t.Parallel()
	path := keyFile(t, pkcs8(rsaKey))
	for _, pair := range [][2]string{
		{"BUDGET_AUDIENCE_SITE", "BUDGET_AUDIENCE_CONNECT"},
		{"BUDGET_AUDIENCE_SITE", "BUDGET_AUDIENCE_MCP"},
		{"BUDGET_AUDIENCE_CONNECT", "BUDGET_AUDIENCE_MCP"},
	} {
		_, err := load(env(map[string]string{pair[1]: good[pair[0]]}), path)
		if err == nil || !strings.Contains(err.Error(), pair[0]) || !strings.Contains(err.Error(), pair[1]) {
			t.Errorf("%v share a tag: %v", pair, err)
		}
	}
}

func TestEveryProblemIsReportedAtOnce(t *testing.T) {
	t.Parallel()
	_, err := load(func(string) string { return "" }, filepath.Join(t.TempDir(), "bank-key.pem"))
	if err == nil {
		t.Fatal("no settings at all were accepted")
	}
	for name := range good {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("%s is not named", name)
		}
	}
	if !strings.Contains(err.Error(), "bank-key.pem") {
		t.Error("the bank key file is not named")
	}
}

func TestABankKeyFileThatIsNoRSAPrivateKeyIsRefusedWithoutShowingIt(t *testing.T) {
	t.Parallel()
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	public := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&rsaKey.PublicKey)})
	whole := pkcs8(rsaKey)
	for name, content := range map[string][]byte{
		"empty":      nil,
		"not PEM":    []byte("hunter2"),
		"cut short":  whole[:len(whole)/2],
		"EC key":     pkcs8(ec),
		"public key": public,
	} {
		path := keyFile(t, content)
		_, err := load(env(nil), path)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if !strings.Contains(err.Error(), path) {
			t.Errorf("%s: the file is not named: %v", name, err)
		}
		for _, line := range strings.Split(string(content), "\n") {
			if line != "" && strings.Contains(err.Error(), line) {
				t.Errorf("%s: the error repeats the file: %v", name, err)
			}
		}
	}
	if _, err := load(env(nil), t.TempDir()); err == nil {
		t.Error("a folder in place of the file was accepted")
	}
}

func TestTheReceiptDoorsAreOptionalAndAWrongOneStopsTheApp(t *testing.T) {
	t.Parallel()
	path := keyFile(t, pkcs8(rsaKey))
	if c, err := load(env(nil), path); err != nil || c.PublicDoor != "" || c.AppsDoor != "" || c.UploadURL != "" {
		t.Errorf("unset: %+v, %v", c, err)
	}
	c, err := load(env(map[string]string{"BUDGET_PUBLIC_DOOR": "unix:/door/public.sock", "BUDGET_APPS_DOOR": "192.0.2.10:8082", "BUDGET_UPLOAD_URL": "https://drop.example.test/budget"}), path)
	if err != nil || c.PublicDoor != "/door/public.sock" || c.AppsDoor != "192.0.2.10:8082" || c.UploadURL != "https://drop.example.test/budget" {
		t.Errorf("set: %+v, %v", c, err)
	}
	for name, values := range map[string][]string{
		"BUDGET_PUBLIC_DOOR": {"/door/public.sock", "unix:public.sock", "192.0.2.10:8082"},
		"BUDGET_APPS_DOOR":   {":8082", "0.0.0.0:8082", "[::]:8082", "gateway:8082", "192.0.2.10", "192.0.2.10:0"},
		"BUDGET_UPLOAD_URL": {"http://drop.example.test/budget", "https://drop.example.test", "https://drop.example.test/budget/",
			"https://drop.example.test/budget#", "https://drop.example.test/budget?a=b", "https://drop.example.test/it's"},
	} {
		for _, value := range values {
			if _, err := load(env(map[string]string{name: value}), path); err == nil || !strings.HasPrefix(err.Error(), name+" ") {
				t.Errorf("%s=%q: %v", name, value, err)
			}
		}
	}
}

func TestTheListOfAppsAReceiptMayBeCopiedToIsOptionalAndAWrongOneStopsTheApp(t *testing.T) {
	t.Parallel()
	path := keyFile(t, pkcs8(rsaKey))
	if c, err := load(env(nil), path); err != nil || c.Handover != nil {
		t.Errorf("unset: %v, %v", c.Handover, err)
	}
	list := "https://files.example.com/drop#=http://files:8080/drop"
	if c, err := load(env(map[string]string{"BUDGET_HANDOVER": list}), path); err != nil || len(c.Handover) != 1 {
		t.Errorf("set: %v, %v", c.Handover, err)
	}
	_, err := load(env(map[string]string{"BUDGET_HANDOVER": "files.example.com"}), path)
	if err == nil || !strings.Contains(err.Error(), "BUDGET_HANDOVER") || strings.Contains(err.Error(), "files.example.com") {
		t.Errorf("wrong: %v", err)
	}
}

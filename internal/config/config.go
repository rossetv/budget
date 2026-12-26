// Package config reads the settings of the installation and refuses to go on without all of them.
package config

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/handover"
)

const bankKeyPath = "/run/secrets/bank-key.pem"

var (
	teamForm        = regexp.MustCompile(`^([a-z0-9-]+\.)+cloudflareaccess\.com$`)
	audienceForm    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	applicationForm = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	// It goes into a command a shell reads, between single quotes.
	uploadForm = regexp.MustCompile(`^https://[a-z0-9.-]+(:[0-9]+)?(/[A-Za-z0-9_.~-]+)+$`)
)

type Config struct {
	Site            string // such as https://budget.example.test, no slash at the end
	Team            string // the Access team's host
	Audiences       map[access.Part]string
	BankApplication string
	BankKey         *rsa.PrivateKey
	Handover        map[string]string // the other apps a receipt may be copied to, as handover.Parse gives them; nil for none

	// The receipt links' own doors and address, each empty where not set.
	PublicDoor string // the path of the socket that takes public links
	AppsDoor   string // the address and port that takes the other apps' links
	UploadURL  string // where a public link points, such as https://drop.example.test/budget
}

// Load gives an error that names everything missing or wrong, one to a line, and never a value.
func Load() (Config, error) {
	return load(os.Getenv, bankKeyPath)
}

func load(getenv func(string) string, keyPath string) (Config, error) {
	var problems []error
	read := func(name string, good func(string) bool, want string) string {
		value := getenv(name)
		switch {
		case value == "":
			problems = append(problems, fmt.Errorf("%s is missing: it must be %s", name, want))
		case !good(value):
			problems = append(problems, fmt.Errorf("%s is wrong: it must be %s", name, want))
		default:
			return value
		}
		return ""
	}

	c := Config{
		Site:            read("BUDGET_SITE", isSite, "the site's address in lower case, such as https://budget.example.test, with nothing after the host"),
		Team:            read("BUDGET_ACCESS_TEAM", teamForm.MatchString, "the Access team's host, such as example.cloudflareaccess.com"),
		BankApplication: read("BUDGET_BANK_APPLICATION", applicationForm.MatchString, "the Enable Banking application id, in the form 00000000-0000-0000-0000-000000000000"),
		Audiences:       make(map[access.Part]string),
	}

	settingOf := make(map[string]string)
	for _, a := range []struct {
		name string
		part access.Part
	}{
		{"BUDGET_AUDIENCE_SITE", access.Site},
		{"BUDGET_AUDIENCE_CONNECT", access.Connect},
		{"BUDGET_AUDIENCE_MCP", access.MCP},
	} {
		tag := read(a.name, audienceForm.MatchString, "the audience tag of its Access application, 64 characters from 0-9 and a-f")
		if tag == "" {
			continue
		}
		if other, taken := settingOf[tag]; taken {
			problems = append(problems, fmt.Errorf("%s is the same as %s: each part needs an Access application of its own, or a proof for one opens the other", a.name, other))
			continue
		}
		settingOf[tag] = a.name
		c.Audiences[a.part] = tag
	}

	if list := getenv("BUDGET_HANDOVER"); list != "" {
		to, err := handover.Parse(list)
		if err != nil {
			problems = append(problems, fmt.Errorf("BUDGET_HANDOVER is wrong: it is %w", err))
		}
		c.Handover = to
	}

	if door := getenv("BUDGET_PUBLIC_DOOR"); door != "" {
		socket, ok := strings.CutPrefix(door, "unix:")
		if !ok || !filepath.IsAbs(socket) {
			problems = append(problems, errors.New("BUDGET_PUBLIC_DOOR is wrong: it must be unix: and the path of a socket, such as unix:/door/public.sock"))
		}
		c.PublicDoor = socket
	}
	if door := getenv("BUDGET_APPS_DOOR"); door != "" {
		// Never every address: only the network the other apps are on reaches this door.
		at, err := netip.ParseAddrPort(door)
		if err != nil || at.Addr().IsUnspecified() || at.Port() == 0 {
			problems = append(problems, errors.New("BUDGET_APPS_DOOR is wrong: it must be one IP address and a port, such as 192.0.2.10:8082"))
		}
		c.AppsDoor = door
	}
	if address := getenv("BUDGET_UPLOAD_URL"); address != "" {
		if !uploadForm.MatchString(address) {
			problems = append(problems, errors.New("BUDGET_UPLOAD_URL is wrong: it must be an address in lower case, such as https://drop.example.test/budget, with no slash at the end"))
		}
		c.UploadURL = address
	}

	key, err := readKey(keyPath)
	if err != nil {
		problems = append(problems, err)
	}
	c.BankKey = key

	if len(problems) > 0 {
		return Config{}, errors.Join(problems...)
	}
	return c, nil
}

func isSite(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Hostname() != "" && value == "https://"+strings.ToLower(u.Host)
}

func readKey(path string) (*rsa.PrivateKey, error) {
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the bank key file cannot be read: %w", err)
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		return nil, fmt.Errorf("the bank key file %s is wrong: it must hold an RSA private key in PEM form", path)
	}
	return key, nil
}

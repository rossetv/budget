package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestAWrongNameListsTheStates(t *testing.T) {
	t.Parallel()
	_, err := parse([]string{"-state", "nothing"}, t.Output())
	if err == nil {
		t.Fatal("it was taken")
	}
	for _, s := range states {
		if !strings.Contains(err.Error(), "\n  "+s.name) {
			t.Errorf("%s is not in the list", s.name)
		}
	}
}

func TestWrongOptionsAreRefused(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"-as", "robin"}, {"-day", "tomorrow"}, {"-day", "1960-01-01"}, {"pace"}} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
}

func TestAsChoosesWhoIsSignedIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-state", "week-fast"}, sam},
		{[]string{"-state", "week-fast", "-as", "alex"}, alex},
		{[]string{"-state", "day", "-as", "jamie"}, jamie},
	} {
		if o, err := parse(tc.args, t.Output()); err != nil || o.as != tc.want {
			t.Errorf("%q signs in %q (%v)", tc.args, o.as, err)
		}
	}
}

// It changes the folder, the environment and the default transport, so it runs alone.
func TestTheProgramServesAStateAndLeavesNothingBehind(t *testing.T) {
	t.Chdir("../..")
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	// This test's own requests must not go through what the program puts in place.
	client := &http.Client{Transport: &http.Transport{}, Timeout: 10 * time.Second}

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	out, in := io.Pipe()
	ended := make(chan error, 1)
	go func() {
		err := run(ctx, []string{"-state", "limit", "-port", "0"}, in, io.Discard)
		_ = in.Close()
		ended <- err
	}()

	var addresses []string
	lines := bufio.NewScanner(out)
	for lines.Scan() && !strings.HasPrefix(lines.Text(), "Ctrl+C") {
		if line := strings.TrimSpace(lines.Text()); strings.HasPrefix(line, "http") {
			addresses = append(addresses, line)
		}
	}
	if len(addresses) == 0 {
		t.Fatalf("it printed no address: %v", <-ended)
	}
	for _, a := range addresses {
		if !strings.HasPrefix(a, "http://127.0.0.1:") {
			t.Errorf("it listens at %s", a)
		}
	}
	resp, err := client.Get(addresses[len(addresses)-1])
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("%s answered %d", addresses[len(addresses)-1], resp.StatusCode)
	}
	checked := false
	for _, a := range addresses {
		if strings.Contains(a, "/static/states/limit.json") {
			checkStateFile(t, client, a)
			checked = true
		}
	}
	if !checked {
		t.Error("it printed no /static/states/ address")
	}
	checkMCPInitialize(t, client, origin(t, addresses[0])+"/mcp")
	if kept, _ := os.ReadDir(temp); len(kept) != 1 {
		t.Errorf("%d folders hold its data", len(kept))
	}

	stop()
	if err := <-ended; err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(temp); len(left) != 0 {
		t.Errorf("%s is left behind", left[0].Name())
	}
}

func TestTheAppHoldsNothingOfTheDevelopmentProgram(t *testing.T) {
	t.Parallel()
	const module = "github.com/rossetv/budget/"
	list, err := exec.CommandContext(t.Context(), "go", "list", "-deps", module+"cmd/budget").Output()
	if err != nil {
		t.Fatal(err)
	}
	packages := strings.Fields(string(list))
	if packages[len(packages)-1] != module+"cmd/budget" {
		t.Fatalf("the list ends with %s", packages[len(packages)-1])
	}
	for _, p := range packages {
		if strings.HasPrefix(p, module+"cmd/dev") || strings.HasPrefix(p, module+"internal/dev") {
			t.Errorf("the app depends on %s", p)
		}
	}
}

func checkStateFile(t *testing.T, client *http.Client, address string) {
	t.Helper()
	resp, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var answer map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("%s answered %d and %v", address, resp.StatusCode, err)
	}
}

func checkMCPInitialize(t *testing.T, client *http.Client, address string) {
	t.Helper()
	//nolint:misspell // the protocol's own method name
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(answer), "protocolVersion") {
		t.Errorf("%s answered %d: %.200s", address, resp.StatusCode, answer)
	}
}

func origin(t *testing.T, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u.Scheme + "://" + u.Host
}

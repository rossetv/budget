package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/handover"
)

// socketPath is short enough for a unix socket, which a test's own folder may not be.
func socketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "d")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "public.sock")
}

// call is one tool call as this person's Claude, giving the answer's parts and its JSON.
func (s *shopping) call(email, tool, arguments string, into any) (parts int) {
	s.t.Helper()
	_, body := send(s.t, "POST", s.site+"/mcp", s.proof(email, access.MCP),
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, arguments))
	var got struct {
		Result struct {
			IsError           bool
			Content           []json.RawMessage
			StructuredContent json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.Result.IsError || json.Unmarshal(got.Result.StructuredContent, into) != nil {
		s.t.Fatalf("%s: %v %s", tool, err, body)
	}
	return len(got.Result.Content)
}

// The run that files receipts each evening, with nobody there: a link for a purchase and a name, the mail
// connector sends the attachment over it, and get_purchase shows what the purchase holds.
func TestTheEveningRunFilesEachReceiptOnce(t *testing.T) {
	for _, ownDoor := range []bool{false, true} {
		t.Run(fmt.Sprint("with a door for the apps: ", ownDoor), func(t *testing.T) {
			s := newShopping(t)
			inside := s.site
			if ownDoor {
				_ = s.stop()
				apps, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				s.app = startWith(t, s.dir, "https://drop.example.test/budget", nil, apps)
				inside = "http://" + apps.Addr().String()
			}
			const prefix = "https://budget.example.test/drop#"
			mail := handover.New(map[string]string{prefix: inside + "/drop"})
			attach := func(link string) (got dropped) {
				t.Helper()
				answer, err := mail.Send(t.Context(), link, []byte(pdfFile), "slip.pdf", time.Time{})
				if err != nil || json.Unmarshal([]byte(answer), &got) != nil {
					t.Fatalf("the mail connector got %q, %v", answer, err)
				}
				return got
			}
			link := func() string {
				address, made := s.namedLink(sam, s.recent, "Till receipt")
				_, token, _ := strings.Cut(address, "#")
				if !strings.Contains(made.Instructions, "give the url whole to the mail connector's upload tool") {
					t.Errorf("the run is told %q", made.Instructions)
				}
				return prefix + token
			}

			first := link()
			if got := attach(first); got.AlreadyThere || got.Receipts != 1 || got.PurchaseID != s.recent {
				t.Errorf("filing it: %+v", got)
			}
			var seen struct {
				Receipts []struct {
					Size      int
					Untrusted struct{ Name string }
				}
			}
			parts := s.call(sam, "get_purchase", fmt.Sprintf(`{"id":%q}`, s.recent), &seen)
			if parts != 2 || len(seen.Receipts) != 1 || seen.Receipts[0].Size != len(pdfFile) || seen.Receipts[0].Untrusted.Name != "Till receipt" {
				t.Errorf("looking: %d parts, %+v", parts, seen)
			}
			for name, again := range map[string]string{"the same link": first, "a new link": link()} {
				if got := attach(again); !got.AlreadyThere || got.Receipts != 1 {
					t.Errorf("sent again over %s: %+v", name, got)
				}
			}
			if all := s.receipts(s.recent); len(all) != 1 {
				t.Errorf("the purchase holds %+v", all)
			}
		})
	}
}

func TestEachDoorTakesItsOwnReceiptLinksAlone(t *testing.T) {
	s := newShopping(t)
	_ = s.stop()
	socket := socketPath(t)
	public, err := listenSocket(socket)
	if err != nil {
		t.Fatal(err)
	}
	apps, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.app = startWith(t, s.dir, "https://drop.example.test/budget", public, apps)
	overSocket := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}}
	t.Cleanup(overSocket.CloseIdleConnections)
	post := func(client *http.Client, address, token string, status int) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address+"/drop", strings.NewReader(pdfFile))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Upload-Token", token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if body, _ := io.ReadAll(resp.Body); resp.StatusCode != status {
			t.Errorf("%s gave %d %s, want %d", address, resp.StatusCode, body, status)
		}
	}

	sum := sha256.Sum256([]byte(pdfFile))
	var made linkAnswer
	s.call(sam, "create_receipt_link", fmt.Sprintf(`{"purchase_id":%q,"size_bytes":%d,"sha256":%q}`, s.recent, len(pdfFile), hex.EncodeToString(sum[:])), &made)
	outside, ok := strings.CutPrefix(made.URL, "https://drop.example.test/budget#")
	if !ok || !strings.Contains(made.Instructions, "--data-binary @FILE 'https://drop.example.test/budget'") {
		t.Fatalf("a public link is %+v", made)
	}
	address, _ := s.link(sam, s.recent)
	_, forApps, _ := strings.Cut(address, "#")
	inside := "http://" + apps.Addr().String()

	post(client, inside, outside, http.StatusNotFound)
	post(overSocket, "http://door", forApps, http.StatusNotFound)
	post(client, s.site, forApps, http.StatusNotFound)
	post(overSocket, "http://door", outside, http.StatusOK)
	post(overSocket, "http://door", outside, http.StatusNotFound)
	post(client, inside, forApps, http.StatusOK)
}

func TestAReceiptSocketLeftBehindIsReplacedAndAnyUserMayWriteToIt(t *testing.T) {
	t.Parallel()
	socket := socketPath(t)
	left, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	left.SetUnlinkOnClose(false)
	_ = left.Close()
	l, err := listenSocket(socket)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	if info, err := os.Stat(socket); err != nil || info.Mode().Perm() != 0o666 {
		t.Errorf("the socket is %v, %v", info, err)
	}
}

func TestACopyThatStopsLeavesTheNewCopysSocket(t *testing.T) {
	t.Parallel()
	socket := socketPath(t)
	old, err := listenSocket(socket)
	if err != nil {
		t.Fatal(err)
	}
	next, err := listenSocket(socket)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = next.Close() }()
	_ = old.Close()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "unix", socket)
	if err != nil {
		t.Fatalf("the new copy cannot be reached: %v", err)
	}
	_ = conn.Close()
}

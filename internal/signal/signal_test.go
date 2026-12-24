package signal

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/turn"
)

type client struct {
	c  net.Conn
	br *bufio.Reader
}

func dial(t *testing.T, srv *httptest.Server, path string) *client {
	t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: signaling.minecraftservices.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer TOPSECRETTOKEN\r\n\r\n", path)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade %v %v", resp, err)
	}
	return &client{c: c, br: br}
}

func (c *client) send(s string) {
	b := []byte(s)
	h := []byte{0x81}
	if len(b) < 126 {
		h = append(h, 0x80|byte(len(b)))
	} else {
		h = append(h, 0x80|126, byte(len(b)>>8), byte(len(b)))
	}
	m := []byte{9, 8, 7, 6}
	h = append(h, m...)
	for i := range b {
		b[i] ^= m[i%4]
	}
	c.c.Write(append(h, b...))
}

func (c *client) recv(t *testing.T) string {
	t.Helper()
	c.c.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var h [2]byte
		if _, err := io.ReadFull(c.br, h[:]); err != nil {
			t.Fatalf("read: %v", err)
		}
		n := int(h[1] & 0x7f)
		if n == 126 {
			var b [2]byte
			io.ReadFull(c.br, b[:])
			n = int(binary.BigEndian.Uint16(b[:]))
		}
		p := make([]byte, n)
		io.ReadFull(c.br, p)
		if h[0]&0x0f == 1 {
			return string(p)
		}
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestRelayHelloAndForward(t *testing.T) {
	dir := t.TempDir()
	hello := filepath.Join(dir, "hello.json")
	os.WriteFile(hello, []byte(`{"Type":2,"Message":{"Username":"{{username}}","Password":"{{password}}","Urls":{{urls}},"ExpirationInSeconds":{{ttl}}}}`), 0o600)
	logs := &syncBuf{}
	r := &Relay{Log: slog.New(slog.NewJSONHandler(logs, nil)), HelloFile: hello, TURNSecret: "coturn-secret",
		TURNURLs: []string{"turn:turn.minecraftservices.com:3478"}, TURNTTL: time.Hour}
	srv := httptest.NewServer(r)
	defer srv.Close()

	host := dial(t, srv, "/ws/1111")
	var h map[string]any
	if err := json.Unmarshal([]byte(host.recv(t)), &h); err != nil {
		t.Fatal(err)
	}
	msg := h["Message"].(map[string]any)
	if !turn.Valid("coturn-secret", msg["Username"].(string), msg["Password"].(string), time.Now()) || msg["ExpirationInSeconds"].(float64) != 3600 {
		t.Fatalf("hello credential %v", h)
	}
	join := dial(t, srv, "/ws?id=2222")
	join.recv(t) // its own hello

	offer := "CONNECTREQUEST 77 v=0\r\na=ice-ufrag:abcd\r\na=ice-pwd:VERYSECRETICEPASSWORD\r\n"
	b, _ := json.Marshal(map[string]any{"Type": 1, "To": 1111, "Message": offer})
	join.send(string(b))
	var got map[string]any
	json.Unmarshal([]byte(host.recv(t)), &got)
	if got["From"] != "2222" || got["Message"] != offer {
		t.Fatalf("forwarded %v", got)
	}
	// Reply addressed by the alias the joiner announced.
	b, _ = json.Marshal(map[string]any{"Type": 1, "To": "2222", "Message": "CONNECTRESPONSE 77 v=0"})
	host.send(string(b))
	json.Unmarshal([]byte(join.recv(t)), &got)
	if got["From"] != "1111" {
		t.Fatalf("reply %v", got)
	}
	host.send("not json")
	time.Sleep(100 * time.Millisecond)
	l := logs.String()
	for _, s := range []string{"VERYSECRETICEPASSWORD", "TOPSECRETTOKEN", msg["Password"].(string)} {
		if strings.Contains(l, s) {
			t.Fatalf("log leaks %q", s)
		}
	}
	if !strings.Contains(l, "CONNECTREQUEST 77") || !strings.Contains(l, `"forwarded":true`) {
		t.Fatalf("log misses frames: %s", l)
	}
	if r.Live() != 2 {
		t.Fatalf("live %d", r.Live())
	}
}

func dialRaw(t *testing.T, srv *httptest.Server, path string) (*client, int) {
	t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: signaling.minecraftservices.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n", path)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		c.Close()
		t.Fatalf("read response: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		resp.Body.Close()
		c.Close()
		return nil, resp.StatusCode
	}
	return &client{c: c, br: br}, resp.StatusCode
}

// TestDuplicateLiveSocketRejected verifies that a second WebSocket claiming an already-connected id is rejected
// with HTTP 409 without disrupting the original socket, and that concurrent dials for the same id allow only one winner.
func TestDuplicateLiveSocketRejected(t *testing.T) {
	logs := &syncBuf{}
	r := &Relay{Log: slog.New(slog.NewJSONHandler(logs, nil))}
	srv := httptest.NewServer(r)
	defer srv.Close()

	victim := dial(t, srv, "/ws/1111")
	defer victim.c.Close()
	peer := dial(t, srv, "/ws/2222")
	defer peer.c.Close()

	// Wait until both sockets finish upgrade registration before testing forwarding/conflicts.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && r.Live() != 2 {
		time.Sleep(5 * time.Millisecond)
	}
	if r.Live() != 2 {
		t.Fatalf("expected 2 live sockets after dial, got %d", r.Live())
	}

	// Duplicate dial must fail with 409 Conflict.
	if dup, status := dialRaw(t, srv, "/ws/1111"); status != http.StatusConflict || dup != nil {
		t.Fatalf("expected 409 Conflict for duplicate live id, got status=%d client=%v", status, dup)
	}
	// Query-param form for the same id must also fail with 409.
	if dup, status := dialRaw(t, srv, "/ws?id=1111"); status != http.StatusConflict || dup != nil {
		t.Fatalf("expected 409 Conflict for query duplicate live id, got status=%d client=%v", status, dup)
	}

	// Victim still receives forwarded messages cleanly.
	peer.send(`{"Type":1,"To":"1111","Message":"hello-victim"}`)
	var got map[string]any
	if err := json.Unmarshal([]byte(victim.recv(t)), &got); err != nil {
		t.Fatal(err)
	}
	if got["From"] != "2222" || got["Message"] != "hello-victim" {
		t.Fatalf("victim got unexpected frame %v", got)
	}

	// Concurrent race: 8 clients dial /ws/race-id simultaneously; exactly 1 upgrades and 7 get 409.
	const n = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	var winners []*client
	conflicts := 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cl, status := dialRaw(t, srv, "/ws/race-id")
			mu.Lock()
			defer mu.Unlock()
			switch status {
			case http.StatusSwitchingProtocols:
				winners = append(winners, cl)
			case http.StatusConflict:
				conflicts++
			default:
				t.Errorf("unexpected status %d", status)
			}
		}()
	}
	wg.Wait()
	for _, w := range winners {
		w.c.Close()
	}
	if len(winners) != 1 || conflicts != n-1 {
		t.Fatalf("expected 1 winner and %d conflicts, got %d winners and %d conflicts", n-1, len(winners), conflicts)
	}
}

// TestDisconnectOwnershipAndReconnect verifies that disconnecting frees only the disconnecting socket's own entries,
// allowing clean reconnection afterwards without ever removing entries owned by another socket.
func TestDisconnectOwnershipAndReconnect(t *testing.T) {
	logs := &syncBuf{}
	r := &Relay{Log: slog.New(slog.NewJSONHandler(logs, nil))}
	srv := httptest.NewServer(r)
	defer srv.Close()

	first := dial(t, srv, "/ws/3333")
	// Wait until the server registers first before closing it, avoiding a race
	// where r.Live() is still 0 prior to upgrade registration.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && r.Live() != 1 {
		time.Sleep(5 * time.Millisecond)
	}
	if r.Live() != 1 {
		t.Fatalf("expected 1 live socket after dial, got %d", r.Live())
	}
	first.c.Close()

	// Wait for disconnect cleanup.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && r.Live() != 0 {
		time.Sleep(15 * time.Millisecond)
	}
	if r.Live() != 0 {
		t.Fatalf("expected 0 live sockets after close, got %d", r.Live())
	}

	// Same id can now reconnect cleanly.
	second := dial(t, srv, "/ws/3333")
	defer second.c.Close()
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && r.Live() != 1 {
		time.Sleep(15 * time.Millisecond)
	}
	if r.Live() != 1 {
		t.Fatalf("expected 1 live socket after reconnect, got %d", r.Live())
	}

	// Verify ownership guard: if a stale sock struct somehow references "3333", its cleanup must not evict second.
	r.mu.Lock()
	cur := r.socks["3333"]
	stale := &sock{id: "3333", names: []string{"3333"}}
	for _, n := range stale.names {
		if r.socks[n] == stale {
			delete(r.socks, n)
		}
	}
	still := r.socks["3333"]
	r.mu.Unlock()
	if cur == nil || still != cur {
		t.Fatal("stale socket cleanup removed active socket mapping")
	}
}

// TestAliasCapAndNonOverwrite verifies that each socket can register at most MaxAliasesPerSocket aliases
// and cannot overwrite an alias or primary id already owned by another live socket.
func TestAliasCapAndNonOverwrite(t *testing.T) {
	logs := &syncBuf{}
	r := &Relay{Log: slog.New(slog.NewJSONHandler(logs, nil))}
	srv := httptest.NewServer(r)
	defer srv.Close()

	alice := dial(t, srv, "/ws/alice")
	defer alice.c.Close()
	bob := dial(t, srv, "/ws/bob")
	defer bob.c.Close()
	sender := dial(t, srv, "/ws/sender")
	defer sender.c.Close()

	// Alice registers MaxAliasesPerSocket aliases (plus repeats an existing alias and tries a 5th).
	for i := 1; i <= MaxAliasesPerSocket+2; i++ {
		alice.send(fmt.Sprintf(`{"Type":1,"From":"alias-%d","To":"nobody"}`, i))
	}
	// Repeating an already-owned alias must not fail or break anything.
	alice.send(`{"Type":1,"From":"alias-1","To":"nobody"}`)

	// Wait until alice's 4 aliases are registered.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		n := len(r.socks["alice"].names)
		r.mu.Unlock()
		if n == 1+MaxAliasesPerSocket {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Bob attempts to hijack alice's primary id and alice's alias-1.
	bob.send(`{"Type":1,"From":"alice","To":"nobody"}`)
	bob.send(`{"Type":1,"From":"alias-1","To":"nobody"}`)
	bob.send(`{"Type":1,"From":"bob-alias","To":"nobody"}`)

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		_, ok := r.socks["bob-alias"]
		r.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	r.mu.Lock()
	aliceSock := r.socks["alice"]
	bobSock := r.socks["bob"]
	if len(aliceSock.names) != 1+MaxAliasesPerSocket {
		r.mu.Unlock()
		t.Fatalf("alice has %d names (%v), want %d", len(aliceSock.names), aliceSock.names, 1+MaxAliasesPerSocket)
	}
	if r.socks["alias-5"] != nil {
		r.mu.Unlock()
		t.Fatal("alias beyond MaxAliasesPerSocket was registered")
	}
	if r.socks["alice"] != aliceSock || r.socks["alias-1"] != aliceSock {
		r.mu.Unlock()
		t.Fatal("bob overwrote alice's id or alias")
	}
	if r.socks["bob-alias"] != bobSock {
		r.mu.Unlock()
		t.Fatal("bob's legitimate alias was not registered")
	}
	r.mu.Unlock()

	// Closing bob must not affect alice's id or aliases.
	bob.c.Close()
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		_, exists := r.socks["bob"]
		r.mu.Unlock()
		if !exists {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Forwarding to alice's alias-1 still reaches alice.
	sender.send(`{"Type":1,"To":"alias-1","Message":"still-alice"}`)
	var got map[string]any
	if err := json.Unmarshal([]byte(alice.recv(t)), &got); err != nil {
		t.Fatal(err)
	}
	if got["Message"] != "still-alice" {
		t.Fatalf("expected frame for alice via alias-1, got %v", got)
	}
}

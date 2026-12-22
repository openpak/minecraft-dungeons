package signal

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/turn"
)

func dialXMPP(t *testing.T, srv *httptest.Server, path string) *client {
	t.Helper()
	c, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: signaling.minecraftservices.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: xmpp\r\n\r\n", path)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade %v %v", resp, err)
	}
	if resp.Header.Get("Sec-WebSocket-Protocol") != "xmpp" {
		t.Fatalf("expected xmpp subprotocol, got %q", resp.Header.Get("Sec-WebSocket-Protocol"))
	}
	return &client{c: c, br: br}
}

func xmppLogin(t *testing.T, cl *client, user, res string) string {
	t.Helper()
	cl.send(`<open xmlns='urn:ietf:params:xml:ns:xmpp-framing' to='signaling.minecraftservices.com' version='1.0'/>`)
	if got := cl.recv(t); !strings.Contains(got, "<open ") {
		t.Fatalf("expected <open>, got %s", got)
	}
	if got := cl.recv(t); !strings.Contains(got, "<mechanism>PLAIN</mechanism>") {
		t.Fatalf("expected SASL mechanisms, got %s", got)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte("\x00" + user + "\x00SUPERSECRETPASSWORD"))
	cl.send(`<auth xmlns='urn:ietf:params:xml:ns:xmpp-sasl' mechanism='PLAIN'>` + b64 + `</auth>`)
	if got := cl.recv(t); !strings.Contains(got, "<success ") {
		t.Fatalf("expected <success>, got %s", got)
	}
	cl.send(`<open xmlns='urn:ietf:params:xml:ns:xmpp-framing' to='signaling.minecraftservices.com' version='1.0'/>`)
	_ = cl.recv(t) // open
	if got := cl.recv(t); !strings.Contains(got, "urn:ietf:params:xml:ns:xmpp-bind") {
		t.Fatalf("expected bind feature, got %s", got)
	}
	cl.send(`<iq type='set' id='b1'><bind xmlns='urn:ietf:params:xml:ns:xmpp-bind'><resource>` + res + `</resource></bind></iq>`)
	bindResp := cl.recv(t)
	jid := extractTagText(bindResp, "jid")
	if jid != user+"@signaling.minecraftservices.com/"+res {
		t.Fatalf("unexpected bound jid %q in %s", jid, bindResp)
	}
	cl.send(`<iq type='set' id='s1'><session xmlns='urn:ietf:params:xml:ns:xmpp-session'/></iq>`)
	if got := cl.recv(t); !strings.Contains(got, "type='result'") {
		t.Fatalf("expected session result, got %s", got)
	}
	return jid
}

func TestXMPPRelayGenRelayTokenAndMessageForwarding(t *testing.T) {
	logs := &syncBuf{}
	var coopCalls atomic.Int32
	r := &Relay{
		Log:        slog.New(slog.NewJSONHandler(logs, nil)),
		TURNSecret: "coturn-xmpp-secret",
		TURNURLs:   []string{"turn:turn.minecraftservices.com:3478"},
		TURNTTL:    time.Hour,
		OnCoopConnect: func(_, _ string) {
			coopCalls.Add(1)
		},
	}
	srv := httptest.NewServer(r)
	defer srv.Close()

	host := dialXMPP(t, srv, "/ws")
	defer host.c.Close()
	hostJID := xmppLogin(t, host, "2535400000000001", "switch")

	// Request TURN credentials via jabber:iq:genrelaytoken.
	host.send(`<iq type='get' id='rt1'><query xmlns='jabber:iq:genrelaytoken'/></iq>`)
	rtResp := host.recv(t)
	if !strings.Contains(rtResp, "genrelaytokenresponse") || !strings.Contains(rtResp, "jabber:iq:genrelaytoken") {
		t.Fatalf("unexpected genrelaytoken response: %s", rtResp)
	}
	// Parse username and password attributes and verify coturn HMAC.
	uIdx := strings.Index(rtResp, "username='")
	pIdx := strings.Index(rtResp, "password='")
	if uIdx < 0 || pIdx < 0 {
		t.Fatalf("missing username/password in %s", rtResp)
	}
	uVal := rtResp[uIdx+len("username='"):]
	uVal = uVal[:strings.IndexByte(uVal, '\'')]
	pVal := rtResp[pIdx+len("password='"):]
	pVal = pVal[:strings.IndexByte(pVal, '\'')]
	if !turn.Valid("coturn-xmpp-secret", uVal, pVal, time.Now()) {
		t.Fatalf("invalid TURN credential minted: user=%q", uVal)
	}

	// Second peer connects and exchanges WebRTC SDP via XMPP <message>.
	join := dialXMPP(t, srv, "/ws")
	defer join.c.Close()
	joinJID := xmppLogin(t, join, "2535400000000002", "switch")

	join.send(`<message to='` + hostJID + `' type='chat'><body>CONNECTREQUEST 42 a=ice-pwd:SECRETICEPASS</body></message>`)
	gotHost := host.recv(t)
	if !strings.Contains(gotHost, "from='"+joinJID+"'") || !strings.Contains(gotHost, "CONNECTREQUEST 42") {
		t.Fatalf("host got unexpected message: %s", gotHost)
	}

	host.send(`<message to='2535400000000002@signaling.minecraftservices.com' type='chat'><body>CONNECTRESPONSE 42 ok</body></message>`)
	gotJoin := join.recv(t)
	if !strings.Contains(gotJoin, "from='"+hostJID+"'") || !strings.Contains(gotJoin, "CONNECTRESPONSE 42") {
		t.Fatalf("join got unexpected message: %s", gotJoin)
	}
	if coopCalls.Load() != 1 {
		t.Fatalf("expected 1 coop connect callback, got %d", coopCalls.Load())
	}

	// Close stream cleanly.
	join.send(`<close xmlns='urn:ietf:params:xml:ns:xmpp-framing'/>`)
	if got := join.recv(t); !strings.Contains(got, "<close ") {
		t.Fatalf("expected <close>, got %s", got)
	}

	// Ensure no secrets leaked into logs.
	l := logs.String()
	for _, secret := range []string{"SUPERSECRETPASSWORD", "SECRETICEPASS", pVal} {
		if strings.Contains(l, secret) {
			t.Fatalf("log leaked secret %q", secret)
		}
	}
}

func TestXMPPReconnectTakesOverAliasAndBlocksCrossUserHijack(t *testing.T) {
	r := &Relay{
		Log:        slog.New(slog.NewJSONHandler(&syncBuf{}, nil)),
		TURNSecret: "secret",
		TURNURLs:   []string{"turn:turn.minecraftservices.com:3478"},
		TURNTTL:    time.Hour,
	}
	srv := httptest.NewServer(r)
	defer srv.Close()

	// Host connects, then reconnects on a new socket before the old socket closes.
	oldHost := dialXMPP(t, srv, "/ws")
	hostJID := xmppLogin(t, oldHost, "2535400000000010", "switch")

	newHost := dialXMPP(t, srv, "/ws")
	defer newHost.c.Close()
	_ = xmppLogin(t, newHost, "2535400000000010", "switch")

	// Closing the stale socket must not remove the live socket's alias.
	oldHost.c.Close()
	time.Sleep(30 * time.Millisecond)

	// Joiner sends SDP to hostJID and must reach newHost.
	join := dialXMPP(t, srv, "/ws")
	defer join.c.Close()
	_ = xmppLogin(t, join, "2535400000000020", "switch")
	// Attempt to bind an alias owned by another user via JSON alias is blocked.
	r.registerAlias(&sock{id: "evil", xmppUser: "2535400000000099"}, hostJID)

	join.send(`<message to='` + hostJID + `' type='chat'><body>CONNECTREQUEST 77</body></message>`)
	got := newHost.recv(t)
	if !strings.Contains(got, "CONNECTREQUEST 77") {
		t.Fatalf("newHost did not receive message after reconnect: %s", got)
	}
}

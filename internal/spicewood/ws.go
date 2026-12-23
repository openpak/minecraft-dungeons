package spicewood

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/ws"
)

const azureWebPubSubProto = "json.reliable.webpubsub.azure.v1"

type wsClient struct {
	accountID string
	profileID string
	connID    string
	reconnTok string
	isServer  bool
	conn      *ws.Conn
	seq       atomic.Uint64
}

// WSHub manages Azure Web PubSub Reliable JSON client and server WebSockets.
type WSHub struct {
	Log     *slog.Logger
	mu      sync.RWMutex
	clients map[string]map[*wsClient]bool // accountID -> set of live client sockets
	servers map[string]*wsClient          // serverID -> live dedicated server socket
}

// NewWSHub creates a WSHub for Spicewood client and server WebSockets.
func NewWSHub() *WSHub {
	return &WSHub{
		clients: map[string]map[*wsClient]bool{},
		servers: map[string]*wsClient{},
	}
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ServeClientWS upgrades a client connection on /websocket/client speaking
// json.reliable.webpubsub.azure.v1. If onConnected is non-nil, it is invoked
// right after the Azure Web PubSub system/connected frame is written.
func (h *WSHub) ServeClientWS(w http.ResponseWriter, r *http.Request, id *Identity, reconnTok string, onConnected func()) {
	conn, err := ws.Accept(w, r, azureWebPubSubProto)
	if err != nil {
		if h.Log != nil {
			h.Log.Warn("spicewood ws accept failed", "err", err, "upgrade", r.Header.Get("Upgrade"), "conn", r.Header.Get("Connection"), "proto", r.Header.Get("Sec-WebSocket-Protocol"))
		}
		return
	}
	if h.Log != nil {
		h.Log.Info("spicewood ws accepted", "profile", id.ProfileID, "proto", conn.Protocol, "req_proto", r.Header.Get("Sec-WebSocket-Protocol"))
	}
	if reconnTok == "" {
		reconnTok = randHex(16)
	}
	cl := &wsClient{
		accountID: id.AccountID,
		profileID: id.ProfileID,
		connID:    randHex(12),
		reconnTok: reconnTok,
		conn:      conn,
	}
	h.mu.Lock()
	if h.clients[id.AccountID] == nil {
		h.clients[id.AccountID] = map[*wsClient]bool{}
	}
	h.clients[id.AccountID][cl] = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		if set := h.clients[id.AccountID]; set != nil {
			delete(set, cl)
			if len(set) == 0 {
				delete(h.clients, id.AccountID)
			}
		}
		h.mu.Unlock()
		_ = conn.Close()
	}()

	// Send Azure Web PubSub system connected frame.
	connected, _ := json.Marshal(map[string]any{
		"type":              "system",
		"event":             "connected",
		"userId":            id.ProfileID,
		"connectionId":      cl.connID,
		"reconnectionToken": cl.reconnTok,
	})
	if err := conn.WriteText(connected); err != nil {
		return
	}
	if onConnected != nil {
		onConnected()
	}

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		t := time.NewTicker(25 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if conn.Ping() != nil {
					return
				}
			}
		}
	}()

	for {
		op, msg, err := conn.Read()
		if err != nil {
			if h.Log != nil {
				h.Log.Info("spicewood ws closed", "profile", id.ProfileID, "err", err)
			}
			return
		}
		if op != ws.OpText {
			continue
		}
		var frame map[string]any
		if json.Unmarshal(msg, &frame) != nil {
			continue
		}
		typ, _ := frame["type"].(string)
		if h.Log != nil {
			h.Log.Info("spicewood ws rx", "profile", id.ProfileID, "type", typ, "len", len(msg))
		}
		switch strings.ToLower(typ) {
		case "ping":
			pong, _ := json.Marshal(map[string]any{"type": "pong"})
			_ = conn.WriteText(pong)
		case "sequenceack":
			// Reliable delivery ack from client; accepted.
		}
	}
}

// ServeServerWS upgrades a dedicated server connection on /websocket/server.
func (h *WSHub) ServeServerWS(w http.ResponseWriter, r *http.Request, serverID string) {
	conn, err := ws.Accept(w, r, azureWebPubSubProto)
	if err != nil {
		return
	}
	cl := &wsClient{
		accountID: serverID,
		profileID: serverID,
		connID:    randHex(12),
		reconnTok: randHex(16),
		isServer:  true,
		conn:      conn,
	}
	h.mu.Lock()
	h.servers[serverID] = cl
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		if h.servers[serverID] == cl {
			delete(h.servers, serverID)
		}
		h.mu.Unlock()
		_ = conn.Close()
	}()

	connected, _ := json.Marshal(map[string]any{
		"type":              "system",
		"event":             "connected",
		"userId":            serverID,
		"connectionId":      cl.connID,
		"reconnectionToken": cl.reconnTok,
	})
	if err := conn.WriteText(connected); err != nil {
		return
	}
	for {
		op, msg, err := conn.Read()
		if err != nil {
			return
		}
		if op != ws.OpText {
			continue
		}
		var frame map[string]any
		if json.Unmarshal(msg, &frame) != nil {
			continue
		}
		if typ, _ := frame["type"].(string); strings.EqualFold(typ, "ping") {
			pong, _ := json.Marshal(map[string]any{"type": "pong"})
			_ = conn.WriteText(pong)
		}
	}
}

// Push sends an Azure Web PubSub reliable JSON message to all live sockets of accountID.
func (h *WSHub) Push(accountID, category, eventType string, payload any) {
	h.mu.RLock()
	set := h.clients[accountID]
	targets := make([]*wsClient, 0, len(set))
	for cl := range set {
		targets = append(targets, cl)
	}
	h.mu.RUnlock()

	bodyBytes, _ := json.Marshal(payload)
	bodyStr := string(bodyBytes)
	for _, cl := range targets {
		seq := cl.seq.Add(1)
		env := map[string]any{
			"type":       "message",
			"from":       "server",
			"dataType":   "json",
			"sequenceId": seq,
			"data": map[string]any{
				"topic":     category,
				"event":     eventType,
				"body":      bodyStr,
				"requestId": "",
			},
		}
		b, err := json.Marshal(env)
		if err == nil {
			if err := cl.conn.WriteText(b); err != nil && h.Log != nil {
				h.Log.Warn("spicewood ws push failed", "profile", cl.profileID, "topic", category, "event", eventType, "err", err)
			} else if h.Log != nil {
				h.Log.Info("spicewood ws tx", "profile", cl.profileID, "topic", category, "event", eventType, "seq", seq, "len", len(b))
			}
		}
	}
}

// CloseAccount closes all live sockets for accountID (used on account erasure).
func (h *WSHub) CloseAccount(accountID string) {
	h.mu.Lock()
	set := h.clients[accountID]
	delete(h.clients, accountID)
	h.mu.Unlock()
	for cl := range set {
		_ = cl.conn.Close()
	}
}

// LiveClients returns the count of active client WebSocket connections.
func (h *WSHub) LiveClients() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	n := 0
	for _, set := range h.clients {
		n += len(set)
	}
	return n
}

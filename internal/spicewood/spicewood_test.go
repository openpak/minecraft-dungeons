package spicewood

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type fakeVerifier struct {
	users map[string]*Identity
}

func (f *fakeVerifier) VerifyPlayFabEntity(_ context.Context, tok string) (*Identity, error) {
	if id, ok := f.users[tok]; ok {
		cp := *id
		return &cp, nil
	}
	return nil, errors.New("bad playfab token")
}

func (f *fakeVerifier) VerifyXBL(_ context.Context, tok string) (*Identity, error) {
	if id, ok := f.users[tok]; ok {
		cp := *id
		return &cp, nil
	}
	return nil, errors.New("bad xbl token")
}

type fakeInventory struct {
	owned map[string][]string
}

func (f *fakeInventory) OwnedGameRefs(_ context.Context, subject string) ([]string, error) {
	return append([]string(nil), f.owned[subject]...), nil
}

func newTestSpicewood(t *testing.T, gameServerAddr string) (*Handler, *httptest.Server, *fakeInventory) {
	t.Helper()
	st, err := OpenStore(context.Background(), "", t.TempDir())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(st.Close)
	signer, err := OpenSigner(t.TempDir())
	if err != nil {
		t.Fatalf("OpenSigner: %v", err)
	}
	inv := &fakeInventory{owned: map[string][]string{
		"acct-alice": {"SW.Item.Cosmetic.Cape.Soul", "SW.Item.Cosmetic.Pet.Blub", "SW.Skin.Pearl"},
	}}
	wsHub := NewWSHub()
	h := &Handler{
		Store:  st,
		Signer: signer,
		Verifier: &fakeVerifier{users: map[string]*Identity{
			"pf-alice": {AccountID: "acct-alice", PlayFabID: "PFALICE", DisplayName: "Alice", Platform: "SWITCH"},
			"pf-bob":   {AccountID: "acct-bob", PlayFabID: "PFBOB", DisplayName: "Bob", Platform: "SWITCH"},
		}},
		WS:        wsHub,
		Parties:   NewPartyManager(wsHub, gameServerAddr, "WestEurope"),
		Inventory: inv,
		S2SSecret: "s2s-test-secret",
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return h, ts, inv
}

func doJSON(t *testing.T, method, rawURL, bearer string, body any) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, rawURL, rdr)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do %s %s: %v", method, rawURL, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return resp.StatusCode, out
}

func dialAzureWS(t *testing.T, wsURL string) (net.Conn, *bufio.Reader) {
	t.Helper()
	u, err := url.Parse(wsURL)
	if err != nil {
		t.Fatalf("parse ws url: %v", err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, 3*time.Second)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	var keyBytes [16]byte
	_, _ = rand.Read(keyBytes[:])
	key := base64.StdEncoding.EncodeToString(keyBytes[:])
	path := u.Path
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + u.Host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Protocol: " + azureWebPubSubProto + "\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatalf("write upgrade: %v", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("read upgrade resp: %v", err)
	}
	if resp.StatusCode != 101 {
		t.Fatalf("ws upgrade status=%d", resp.StatusCode)
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		t.Fatalf("bad Sec-WebSocket-Accept")
	}
	if resp.Header.Get("Sec-WebSocket-Protocol") != azureWebPubSubProto {
		t.Fatalf("got subprotocol %q, want %q", resp.Header.Get("Sec-WebSocket-Protocol"), azureWebPubSubProto)
	}
	return conn, br
}

func readWSFrame(t *testing.T, conn net.Conn, br *bufio.Reader) map[string]any {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hdr [2]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		t.Fatalf("read ws header: %v", err)
	}
	n := int(hdr[1] & 0x7f)
	if n == 126 {
		var ext [2]byte
		_, _ = io.ReadFull(br, ext[:])
		n = int(binary.BigEndian.Uint16(ext[:]))
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(br, payload); err != nil {
		t.Fatalf("read ws payload: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("unmarshal ws json %q: %v", string(payload), err)
	}
	return out
}

func TestSpicewoodFullFlowLoginCosmeticsCharactersSASPartiesAndErase(t *testing.T) {
	h, ts, _ := newTestSpicewood(t, "")

	// 1. Login with PlayFab token -> Spicewood Bearer JWT + Rewards entitlements.
	st, loginAlice := doJSON(t, "POST", ts.URL+"/login/playfab", "", map[string]any{"playfabToken": "pf-alice"})
	if st != http.StatusOK {
		t.Fatalf("login alice: %d %v", st, loginAlice)
	}
	tokAlice := loginAlice["access_token"].(string)
	if loginAlice["userName"] == "" || loginAlice["userName"] != loginAlice["user_hash"] || tokAlice == "" {
		t.Fatalf("unexpected login response: %v", loginAlice)
	}

	st, loginBob := doJSON(t, "POST", ts.URL+"/login/playfab", "", map[string]any{"playfabToken": "pf-bob"})
	if st != http.StatusOK {
		t.Fatalf("login bob: %d %v", st, loginBob)
	}
	tokBob := loginBob["access_token"].(string)

	// 2. Entitlements, BOM schedule, Accessibility, Terms.
	st, ent := doJSON(t, "POST", ts.URL+"/spicewood/entitlement/nintendo", tokAlice, map[string]any{})
	if st != http.StatusOK || len(ent["entitlements"].([]any)) < 2 {
		t.Fatalf("nintendo entitlement: %d %v", st, ent)
	}
	resp, err := http.Get(ts.URL + "/spicewood/config/bom/schedule")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("bom schedule failed: %v", err)
	}
	resp.Body.Close()

	// 3. Profile inventory includes Rewards cosmetics + promo code claim adds Snow Golem Cape.
	st, invResp := doJSON(t, "GET", ts.URL+"/spicewood/profiles/inventory", tokAlice, nil)
	if st != http.StatusOK {
		t.Fatalf("inventory: %d %v", st, invResp)
	}
	premRaw, _ := json.Marshal(invResp["premiumInventory"])
	for _, want := range []string{"SW.Item.Cosmetic.Cape.Soul", "SW.Item.Cosmetic.Pet.Blub", "SW.Skin.Pearl"} {
		if !strings.Contains(string(premRaw), want) {
			t.Fatalf("inventory missing %q: %s", want, premRaw)
		}
	}

	st, claim := doJSON(t, "POST", ts.URL+"/spicewood/codes/claim", tokAlice, map[string]any{"redeemCode": "OPENPAK-SNOW"})
	if st != http.StatusOK || !strings.Contains(claim["claimMessage"].(string), "Snow Golem") {
		t.Fatalf("code claim: %d %v", st, claim)
	}
	st, invAfter := doJSON(t, "GET", ts.URL+"/spicewood/profiles/inventory", tokAlice, nil)
	premAfter, _ := json.Marshal(invAfter["premiumInventory"])
	if !strings.Contains(string(premAfter), "SW.Item.Cosmetic.Cape.SnowGolem") {
		t.Fatalf("claimed cape missing from inventory: %s", premAfter)
	}

	// 4. Create Online Hero, upload save blob via signed SAS URL with x-ms-meta-*, read back, update loadout, clone.
	st, charResp := doJSON(t, "POST", ts.URL+"/spicewood/characters/online", tokAlice, map[string]any{
		"playerType": "PLAYER",
		"skin":       "SW.Skin.Pearl",
	})
	if st != http.StatusCreated {
		t.Fatalf("create char: %d %v", st, charResp)
	}
	charID := charResp["id"].(string)
	sasURL := charResp["sasUrl"].(map[string]any)["url"].(string)

	putReq, _ := http.NewRequest("PUT", sasURL, bytes.NewReader([]byte("SAVE-BINARY-V1220")))
	putReq.Header.Set("x-ms-meta-version", "1.2.2.0")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil || putResp.StatusCode != http.StatusCreated {
		t.Fatalf("sas PUT failed: err=%v status=%v", err, putResp)
	}
	putResp.Body.Close()

	getResp, err := http.Get(sasURL)
	if err != nil || getResp.StatusCode != http.StatusOK {
		t.Fatalf("sas GET failed: %v", err)
	}
	gotBlob, _ := io.ReadAll(getResp.Body)
	getResp.Body.Close()
	if string(gotBlob) != "SAVE-BINARY-V1220" || getResp.Header.Get("x-ms-meta-version") != "1.2.2.0" {
		t.Fatalf("unexpected blob=%q meta=%q", string(gotBlob), getResp.Header.Get("x-ms-meta-version"))
	}

	st, upd := doJSON(t, "PUT", ts.URL+"/spicewood/characters/loadout", tokAlice, map[string]any{
		"characterId": charID,
		"loadout": []map[string]string{
			{"type": "SW.ItemSlot.Skin", "value": "SW.Skin.Pearl"},
			{"type": "SW.ItemSlot.Cape", "value": "SW.Item.Cosmetic.Cape.SnowGolem"},
		},
	})
	if st != http.StatusOK || len(upd["loadout"].([]any)) != 2 {
		t.Fatalf("update loadout: %d %v", st, upd)
	}

	// 5. Negotiate Azure Web PubSub Reliable WebSocket, connect, create party, join by code, verify live push.
	st, neg := doJSON(t, "POST", ts.URL+"/websocket/client/negotiate", tokAlice, nil)
	if st != http.StatusOK {
		t.Fatalf("negotiate: %d %v", st, neg)
	}
	wsConn, wsBR := dialAzureWS(t, neg["url"].(string))
	defer wsConn.Close()
	connEvt := readWSFrame(t, wsConn, wsBR)
	if connEvt["type"] != "system" || connEvt["event"] != "connected" || connEvt["connectionId"] == "" {
		t.Fatalf("unexpected ws connected frame: %v", connEvt)
	}
	// Backend automatically creates the player's party and pushes Party/PartyCreated on connect.
	autoPartyEvt := readWSFrame(t, wsConn, wsBR)
	if autoPartyEvt["type"] != "message" || autoPartyEvt["data"].(map[string]any)["topic"] != "Party" || autoPartyEvt["data"].(map[string]any)["event"] != "PartyCreated" {
		t.Fatalf("expected auto Party/PartyCreated push on connect, got %v", autoPartyEvt)
	}
	var autoBody map[string]any
	if err := json.Unmarshal([]byte(autoPartyEvt["data"].(map[string]any)["body"].(string)), &autoBody); err != nil {
		t.Fatalf("unmarshal auto PartyCreated body: %v", err)
	}
	if _, ok := autoBody["updatePartyMemberIds"].([]any); !ok {
		t.Fatalf("expected updatePartyMemberIds in PartyCreated body, got %v", autoBody)
	}

	st, party := doJSON(t, "POST", ts.URL+"/spicewood/parties/", tokAlice, map[string]any{
		"partyType":        "FRIENDS",
		"crossPlayEnabled": true,
		"characterId":      charID,
	})
	if st != http.StatusCreated {
		t.Fatalf("create party: %d %v", st, party)
	}
	partyID := party["id"].(string)
	partyCode := party["code"].(string)
	createdEvt := readWSFrame(t, wsConn, wsBR)
	if createdEvt["type"] != "message" || createdEvt["data"].(map[string]any)["topic"] != "Party" || createdEvt["data"].(map[string]any)["event"] != "PartyCreated" {
		t.Fatalf("expected Party/PartyCreated push, got %v", createdEvt)
	}

	st, joined := doJSON(t, "POST", ts.URL+"/spicewood/parties/join/code", tokBob, map[string]any{"code": partyCode})
	if st != http.StatusOK || len(joined["partyMembers"].([]any)) != 2 {
		t.Fatalf("bob join by code: %d %v", st, joined)
	}
	joinEvt := readWSFrame(t, wsConn, wsBR)
	if joinEvt["data"].(map[string]any)["event"] != "PlayerJoined" {
		t.Fatalf("expected PlayerJoined push, got %v", joinEvt)
	}

	// 6. Without a dedicated UE5 server attached, /gamesession returns COULD_NOT_START_GAME_SERVER cleanly.
	st, gsErr := doJSON(t, "POST", ts.URL+"/spicewood/parties/"+partyID+"/gamesession", tokAlice, map[string]any{"regions": []string{"WestEurope"}})
	if st != http.StatusServiceUnavailable || gsErr["errorCode"] != "COULD_NOT_START_GAME_SERVER" {
		t.Fatalf("expected COULD_NOT_START_GAME_SERVER, got %d %v", st, gsErr)
	}
	reqEvt := readWSFrame(t, wsConn, wsBR)
	if reqEvt["data"].(map[string]any)["event"] != "ServerRequested" {
		t.Fatalf("expected ServerRequested push, got %v", reqEvt)
	}

	// 7. Attach a dedicated UE5 server via S2S /spicewood/dev/parties/{id}/attach -> emits Party:ServerReady.
	attachBody, _ := json.Marshal(GameSessionInfo{
		Region:      "WestEurope",
		IPv4Address: "198.51.100.42",
		Ports:       []GamePortInfo{{Name: "GamePort", Port: 7777, Protocol: "UDP"}},
	})
	attachReq, _ := http.NewRequest("POST", ts.URL+"/spicewood/dev/parties/"+partyID+"/attach", bytes.NewReader(attachBody))
	attachReq.Header.Set("x-minecraft-s2s-secret", "s2s-test-secret")
	attachResp, err := http.DefaultClient.Do(attachReq)
	if err != nil || attachResp.StatusCode != http.StatusOK {
		t.Fatalf("s2s attach failed: err=%v resp=%v", err, attachResp)
	}
	attachResp.Body.Close()
	readyEvt := readWSFrame(t, wsConn, wsBR)
	dataMap := readyEvt["data"].(map[string]any)
	if dataMap["topic"] != "Party" || dataMap["event"] != "ServerReady" {
		t.Fatalf("expected Party/ServerReady push, got %v", readyEvt)
	}
	if bodyStr, ok := dataMap["body"].(string); !ok || !strings.Contains(bodyStr, "198.51.100.42") {
		t.Fatalf("expected JSON body string with server IP, got %v", dataMap["body"])
	}

	// 8. Account erasure removes Alice's characters, blobs, claimed codes, and closes sockets.
	rows, err := h.EraseAccount(context.Background(), "acct-alice")
	if err != nil || rows < 2 {
		t.Fatalf("EraseAccount: rows=%d err=%v", rows, err)
	}
	charsAfter, _ := h.Store.ListCharacters(context.Background(), "acct-alice")
	if len(charsAfter) != 0 {
		t.Fatalf("expected 0 chars after erase, got %d", len(charsAfter))
	}
}

func TestSpicewoodMatchmakingAndConfiguredDedicatedServer(t *testing.T) {
	_, ts, _ := newTestSpicewood(t, "145.241.199.19:7777")
	_, la := doJSON(t, "POST", ts.URL+"/login/playfab", "", map[string]any{"playfabToken": "pf-alice"})
	_, lb := doJSON(t, "POST", ts.URL+"/login/playfab", "", map[string]any{"playfabToken": "pf-bob"})
	tokA, tokB := la["access_token"].(string), lb["access_token"].(string)

	_, pA := doJSON(t, "POST", ts.URL+"/spicewood/parties/", tokA, map[string]any{"partyType": "PUBLIC"})
	_, _ = doJSON(t, "POST", ts.URL+"/spicewood/parties/", tokB, map[string]any{"partyType": "PUBLIC"})

	st, mmA := doJSON(t, "POST", ts.URL+"/spicewood/matchmaking/", tokA, map[string]any{"regions": []string{"WestEurope"}})
	if st != http.StatusOK || mmA["status"] != "QUEUED" {
		t.Fatalf("mmA: %d %v", st, mmA)
	}
	st, mmB := doJSON(t, "POST", ts.URL+"/spicewood/matchmaking/", tokB, map[string]any{"regions": []string{"WestEurope"}})
	if st != http.StatusOK || mmB["status"] != "MATCHED" {
		t.Fatalf("mmB: %d %v", st, mmB)
	}

	// RequestGameSession with DUNGEONS2_GAME_SERVER_ADDR configured succeeds immediately.
	st, gs := doJSON(t, "POST", ts.URL+"/spicewood/parties/"+pA["id"].(string)+"/gamesession", tokA, map[string]any{"regions": []string{"WestEurope"}})
	if st != http.StatusOK {
		t.Fatalf("gamesession with configured server: %d %v", st, gs)
	}
	gameSess := gs["gameSession"].(map[string]any)
	if gameSess["ipV4Address"] != "145.241.199.19" {
		t.Fatalf("unexpected ipV4Address: %v", gameSess)
	}
}

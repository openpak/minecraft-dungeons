// Command dungeonsd serves Minecraft Dungeons (01006C100EC08000) and
// Minecraft Dungeons II (0100A7C01B792000, codename Spicewood) online services
// for OpenPak:
//   - :23520 — api.minecraftservices.com (Minecraft Dungeons 1 fixtures) +
//     vex.minecraftservices.com / s2s-vex.minecraftservices.com (Minecraft
//     Dungeons II full Spicewood VEX HTTP + Azure Web PubSub WebSocket backend)
//   - :23521 — signaling.minecraftservices.com:5443/ws (Minecraft Dungeons 1
//     WebRTC signaling websocket with coturn TURN REST credentials)
//   - :23522 — /health, /healthz, /seen, and DELETE /internal/accounts/{id}/data
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-dungeons/internal/api"
	"github.com/openpak/minecraft-dungeons/internal/dungeons1"
	sig "github.com/openpak/minecraft-dungeons/internal/signal"
	"github.com/openpak/minecraft-dungeons/internal/spicewood"
)

var version = "dev"

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func secretEnv(valKey, fileKey string) string {
	if p := strings.TrimSpace(os.Getenv(fileKey)); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			if s := strings.TrimSpace(string(b)); s != "" {
				return s
			}
		}
	}
	return strings.TrimSpace(os.Getenv(valKey))
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		addr := env("DUNGEONS_HEALTH_ADDR", ":23522")
		if strings.HasPrefix(addr, ":") {
			addr = "127.0.0.1" + addr
		}
		c := http.Client{Timeout: 3 * time.Second}
		r, err := c.Get("http://" + addr + "/health")
		if err != nil || r.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("dungeonsd", "err", err)
		os.Exit(1)
	}
}

// Handlers builds the Minecraft Dungeons 1 API stand-in and WebRTC signaling relay.
func Handlers(log *slog.Logger) (*api.Handler, *sig.Relay) {
	status, _ := strconv.Atoi(os.Getenv("DUNGEONS_DEFAULT_STATUS"))
	a := &api.Handler{Log: log, FixtureDir: env("DUNGEONS_FIXTURES", "/app/fixtures"), DefaultStatus: status}
	var urls []string
	for _, u := range strings.Split(env("DUNGEONS_TURN_URLS", "stun:turn.minecraftservices.com:3478,turn:turn.minecraftservices.com:3478"), ",") {
		if u = strings.TrimSpace(u); u != "" {
			urls = append(urls, u)
		}
	}
	ttl, _ := time.ParseDuration(env("DUNGEONS_TURN_TTL", "12h"))
	r := &sig.Relay{Log: log, HelloFile: os.Getenv("DUNGEONS_SIGNAL_HELLO"), TURNSecret: env("DUNGEONS_TURN_SECRET", os.Getenv("VOICE_TURN_SECRET")),
		TURNURLs: urls, TURNTTL: ttl}
	return a, r
}

func buildSpicewood(ctx context.Context, log *slog.Logger) (*spicewood.Handler, func(), error) {
	storageDir := env("DUNGEONS_STORAGE_DIR", "")
	store, err := spicewood.OpenStore(ctx, os.Getenv("DUNGEONS_DATABASE_URL"), storageDir)
	if err != nil {
		return nil, nil, err
	}
	signer, err := spicewood.OpenSigner(storageDir)
	if err != nil {
		store.Close()
		return nil, nil, err
	}

	pfKey := secretEnv("PLAYFAB_INTERNAL_KEY", "PLAYFAB_INTERNAL_KEY_FILE")
	if pfKey == "" {
		pfKey = secretEnv("NX_INTERNAL_KEY", "NX_INTERNAL_KEY_FILE")
	}
	xblKey := secretEnv("XBL_INTERNAL_KEY", "XBL_INTERNAL_KEY_FILE")
	if xblKey == "" {
		xblKey = secretEnv("WEBSITE_INTERNAL_KEY", "WEBSITE_INTERNAL_KEY_FILE")
	}
	verifier := &spicewood.HTTPVerifier{
		PlayFabURL: env("PLAYFAB_INTERNAL_URL", "http://openpak-playfab:22651"),
		PlayFabKey: pfKey,
		XBLURL:     env("XBL_INTERNAL_URL", "http://openpak-xbl:23513"),
		XBLKey:     xblKey,
	}

	rewardsURL := strings.TrimSpace(os.Getenv("REWARDS_EVENTS_URL"))
	rewardsKey := secretEnv("REWARDS_EVENTS_KEY", "REWARDS_EVENTS_KEY_FILE")
	var rewardsClient *emit.Client
	var invFetcher spicewood.InventoryFetcher
	if rewardsURL != "" && rewardsKey != "" {
		rewardsClient = emit.New(emit.Config{
			URL:    rewardsURL,
			Key:    rewardsKey,
			Source: "minecraft-dungeons",
		})
		invFetcher = &spicewood.WalletInventory{
			Wallet: &emit.Wallet{
				Profile: emit.Profile{
					Game:      spicewood.GameID,
					Namespace: "switch",
					Inventory: true,
				},
				URL: rewardsURL,
				Key: rewardsKey,
			},
		}
	}

	wsHub := spicewood.NewWSHub()
	pm := spicewood.NewPartyManager(wsHub, os.Getenv("DUNGEONS2_GAME_SERVER_ADDR"), env("DUNGEONS2_GAME_SERVER_REGION", "WestEurope"))

	h := &spicewood.Handler{
		Log:        log,
		Store:      store,
		Signer:     signer,
		Verifier:   verifier,
		WS:         wsHub,
		Parties:    pm,
		Inventory:  invFetcher,
		Rewards:    rewardsClient,
		S2SSecret:  secretEnv("DUNGEONS2_S2S_SECRET", "DUNGEONS2_S2S_SECRET_FILE"),
		PublicHost: strings.TrimSpace(os.Getenv("DUNGEONS2_PUBLIC_HOST")),
	}
	cleanup := func() {
		if rewardsClient != nil {
			fctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			rewardsClient.Close(fctx)
			cancel()
		}
		store.Close()
	}
	return h, cleanup, nil
}

func run(log *slog.Logger) error {
	a, r := Handlers(log)
	if r.TURNSecret == "" {
		log.Warn("no TURN secret: credentials in the hello template will not be accepted by coturn")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sw, cleanupSW, err := buildSpicewood(ctx, log)
	if err != nil {
		return err
	}
	defer cleanupSW()

	d1Store, err := dungeons1.NewStoreWithPool(ctx, sw.Store.Pool())
	if err != nil {
		return err
	}
	var d1Inv spicewood.InventoryFetcher
	if rwURL, rwKey := strings.TrimSpace(os.Getenv("REWARDS_EVENTS_URL")), secretEnv("REWARDS_EVENTS_KEY", "REWARDS_EVENTS_KEY_FILE"); rwURL != "" && rwKey != "" {
		d1Inv = &dungeons1.AccountInventory{
			URL:  rwURL,
			Key:  rwKey,
			Game: dungeons1.GameID,
		}
	}
	var entSigner *dungeons1.EntitlementSigner
	if pemText := secretEnv("DUNGEONS_ENTITLEMENTS_KEY_PEM", "DUNGEONS_ENTITLEMENTS_KEY_FILE"); pemText != "" {
		entSigner, err = dungeons1.ParseEntitlementSigner([]byte(pemText))
		if err != nil {
			return fmt.Errorf("entitlements key: %w", err)
		}
		log.Info("mcd1 entitlements RS256 signer loaded from env")
	} else {
		keyPath := filepath.Join(env("DUNGEONS_STORAGE_DIR", "./data"), "entitlements-rsa4096.pem")
		entSigner, err = dungeons1.LoadEntitlementSigner(keyPath)
		if err != nil {
			return fmt.Errorf("entitlements key %s: %w", keyPath, err)
		}
		if entSigner != nil {
			log.Info("mcd1 entitlements RS256 signer loaded", "path", keyPath)
		}
	}
	d1 := &dungeons1.Handler{
		Log:          log,
		Store:        d1Store,
		Signer:       sw.Signer,
		Entitlements: entSigner,
		Verifier:     sw.Verifier,
		Inventory:    d1Inv,
		Rewards:      sw.Rewards,
		Fallback:     a,
	}
	r.OnCoopConnect = func(fromUser, toTarget string) {
		if sw.Rewards == nil {
			return
		}
		dayKey := time.Now().UTC().Format("2006-01-02")
		for _, u := range []string{fromUser, toTarget} {
			if acct := d1.AccountForUser(u); acct != "" {
				evID := "mcd1:coop:" + acct + ":" + dayKey
				sw.Rewards.Event(emit.Event{
					ID:      evID,
					Account: acct,
					Metric:  "mcd1_coop_sessions",
					Delta:   1,
					Keys:    []string{evID},
				})
			}
		}
	}

	// Route Minecraft Dungeons II (vex.minecraftservices.com + /spicewood/* +
	// /login/playfab + /websocket/*) to Spicewood, Minecraft Dungeons 1
	// LiveOps endpoints natively to dungeons1 (unless overridden by a fixture),
	// and any remaining paths to the fixture stand-in.
	apiRouter := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if spicewood.IsSpicewoodRequest(req) {
			sw.ServeHTTP(w, req)
			return
		}
		if !a.HasFixture(req.Method, req.URL.Path) && dungeons1.Handles(req) {
			d1.ServeHTTP(w, req)
			return
		}
		a.ServeHTTP(w, req)
	})

	errc := make(chan error, 3)
	var servers []*http.Server
	listen := func(name, addr string, h http.Handler) error {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		s := &http.Server{Handler: h, ReadHeaderTimeout: 15 * time.Second}
		servers = append(servers, s)
		log.Info("listening", "listener", name, "addr", addr, "version", version)
		go func() {
			if err := s.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errc <- err
			}
		}()
		return nil
	}
	if err := listen("api", env("DUNGEONS_API_ADDR", ":23520"), apiRouter); err != nil {
		return err
	}
	if err := listen("signal", env("DUNGEONS_SIGNAL_ADDR", ":23521"), r); err != nil {
		return err
	}

	eraseKey := secretEnv("ACCOUNT_ERASE_KEY", "ACCOUNT_ERASE_KEY_FILE")
	hm := http.NewServeMux()
	okHealth := func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) }
	hm.HandleFunc("/health", okHealth)
	hm.HandleFunc("/healthz", okHealth)
	hm.HandleFunc("/seen", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"api":               a.Seen(),
			"signal_live":       r.Live(),
			"spicewood_ws_live": sw.WS.LiveClients(),
		})
	})
	hm.HandleFunc("/internal/accounts/", func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodDelete || !strings.HasSuffix(req.URL.Path, "/data") {
			http.NotFound(w, req)
			return
		}
		if eraseKey == "" {
			http.Error(w, "account erasure not configured", http.StatusServiceUnavailable)
			return
		}
		got := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		if len(got) != len(eraseKey) || subtle.ConstantTimeCompare([]byte(got), []byte(eraseKey)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		acctID := strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/internal/accounts/"), "/data")
		acctID = strings.Trim(acctID, "/")
		if acctID == "" {
			http.Error(w, "missing account id", http.StatusBadRequest)
			return
		}
		rowsSW, err := sw.EraseAccount(req.Context(), acctID)
		if err != nil {
			log.Error("account erase failed", "err", err)
			http.Error(w, "erase failed", http.StatusInternalServerError)
			return
		}
		rowsD1, err := d1.EraseAccount(req.Context(), acctID)
		if err != nil {
			log.Error("account erase mcd1 failed", "err", err)
			http.Error(w, "erase failed", http.StatusInternalServerError)
			return
		}
		rows := rowsSW + rowsD1
		log.Info("account erased", "service", "minecraft-dungeons", "rows", rows)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"service": "minecraft-dungeons", "rows": rows})
	})

	if err := listen("health", env("DUNGEONS_HEALTH_ADDR", ":23522"), hm); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
	case err := <-errc:
		return err
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range servers {
		_ = s.Shutdown(sctx)
	}
	return nil
}

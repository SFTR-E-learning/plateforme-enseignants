package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"plateforme/internal/security"
	"plateforme/internal/store"
)

// App wires handlers to the repository. The store is the JSON snapshot
// implementation; a Postgres Repository can be swapped in NewApp unchanged.
type App struct {
	db            store.Repository
	dataDir       string
	secret        []byte
	chargilyKey   string
	chargilyBase  string
	simPayments   bool
	publicURL     string
	admins        map[string]bool
	rl            *rateLimiter
	uploadsDir    string
	MaxUploadSize int64
	// trustedProxy is the address of the reverse proxy allowed to assert
	// X-Forwarded-For. Empty means no header is ever believed.
	trustedProxy string
}

const tokenTTL = 24 * time.Hour

func NewApp(db store.Repository, dataDir string) *App {
	a := &App{
		db:            db,
		dataDir:       dataDir,
		chargilyKey:   os.Getenv("CHARGILY_SECRET_KEY"),
		chargilyBase:  os.Getenv("CHARGILY_BASE_URL"),
		publicURL:     os.Getenv("PUBLIC_URL"),
		admins:        map[string]bool{},
		rl:            newRateLimiter(),
		uploadsDir:    filepath.Join(dataDir, "uploads"),
		MaxUploadSize: 15 << 20,
	}
	if a.chargilyBase == "" {
		a.chargilyBase = "https://pay.chargily.dz"
	}
	if a.publicURL == "" {
		a.publicURL = "http://localhost:8080"
	}
	// Payments never default to simulated: a deployment that forgets its key
	// must refuse to boot rather than silently hand out free content.
	a.simPayments = os.Getenv("SIMULATE_PAYMENTS") == "true"
	a.trustedProxy = strings.TrimSpace(os.Getenv("TRUSTED_PROXY_IP"))
	for _, e := range strings.Split(os.Getenv("ADMIN_EMAILS"), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			a.admins[e] = true
		}
	}
	a.secret = loadOrCreateSecret(filepath.Join(dataDir, ".jwt_secret"))
	os.MkdirAll(a.uploadsDir, 0o700)
	return a
}

// ValidateBoot refuses a deployment that has neither a live Chargily key nor
// the explicit simulation flag: a missing key must never silently mean "give
// everything for free".
func (a *App) ValidateBoot() error {
	if a.chargilyKey == "" && !a.simPayments {
		return errors.New("aucun mode de paiement configure: definissez CHARGILY_SECRET_KEY, ou SIMULATE_PAYMENTS=true pour une demonstration locale")
	}
	return nil
}

func loadOrCreateSecret(path string) []byte {
	if env := os.Getenv("JWT_SECRET"); env != "" {
		return []byte(env)
	}
	if raw, err := os.ReadFile(path); err == nil && len(raw) >= 32 {
		return raw
	}
	buf := make([]byte, 32)
	rand.Read(buf)
	os.WriteFile(path, buf, 0o600)
	return buf
}

type Claims struct {
	Sub     string `json:"sub"`
	Email   string `json:"email"`
	Role    string `json:"role"`
	Purpose string `json:"purpose,omitempty"`
	Iat     int64  `json:"iat"`
	Exp     int64  `json:"exp"`
}

func (c *Claims) Expired() bool { return time.Now().Unix() > c.Exp }

func (a *App) issueToken(u *store.User, purpose string, ttl time.Duration) (string, error) {
	now := time.Now()
	return security.SignJWT(a.secret, &Claims{
		Sub: u.ID, Email: u.Email, Role: u.Role, Purpose: purpose,
		Iat: now.Unix(), Exp: now.Add(ttl).Unix(),
	})
}

func (a *App) claims(r *http.Request) *Claims {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil
	}
	c := &Claims{}
	if err := security.VerifyJWT(a.secret, strings.TrimPrefix(h, "Bearer "), c); err != nil {
		return nil
	}
	return c
}

// auth returns the logged-in user or writes 401.
func (a *App) auth(w http.ResponseWriter, r *http.Request) *store.User {
	c := a.claims(r)
	if c == nil || c.Purpose != "" {
		writeErr(w, http.StatusUnauthorized, "Authentification requise.")
		return nil
	}
	u := a.db.GetUser(c.Sub)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "Compte introuvable.")
		return nil
	}
	return u
}

// authRole additionally checks the server-side role (never the client one).
func (a *App) authRole(w http.ResponseWriter, r *http.Request, roles ...string) *store.User {
	u := a.auth(w, r)
	if u == nil {
		return nil
	}
	for _, role := range roles {
		if role == "any" || u.Role == role {
			return u
		}
	}
	writeErr(w, http.StatusForbidden, "Droits insuffisants pour cette operation.")
	return nil
}

// isAdmin reports whether the account holds the stored admin role. ADMIN_EMAILS
// never grants admin: it only reserves addresses against signup.
func (a *App) isAdmin(u *store.User) bool {
	return u != nil && u.Role == "admin"
}

// ---------------------------------------------------------------- helpers

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode: %v", err)
	}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, v interface{}) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Requete invalide.")
		return false
	}
	if err := json.Unmarshal(body, v); err != nil {
		writeErr(w, http.StatusBadRequest, "Corps JSON invalide.")
		return false
	}
	return true
}

func atoiDef(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func (a *App) logActivity(u *store.User, kind, msg string) {
	if u == nil {
		return
	}
	a.db.AddActivity(&store.Activity{
		ID: security.NewTokenID(), UserID: u.ID, Kind: kind,
		Message: msg, CreatedAt: time.Now().UTC(),
	})
}

// constantTimeEqual compares two hex signatures in constant time.
func constantTimeEqual(aStr, bStr string) bool {
	return subtle.ConstantTimeCompare([]byte(aStr), []byte(bStr)) == 1
}

// ------------------------------------------------------------- middleware

type rateLimiter struct {
	mu      sync.Mutex
	hits    map[string][]time.Time
	maxKeys int
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]time.Time{}, maxKeys: 4096}
}

// allow implements a fixed window counter per key (in memory, per process).
// Keys are never trusted to be few: an attacker rotating source addresses or
// emails would otherwise grow the map without bound, so past maxKeys entries
// the expired buckets are swept and, if that is not enough, the oldest half is
// dropped. Dropping only ever relaxes a limit for a key that had no recent hit.
func (rl *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	kept := rl.hits[key][:0]
	for _, t := range rl.hits[key] {
		if now.Sub(t) < window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		rl.hits[key] = kept
		return false
	}
	rl.hits[key] = append(kept, now)
	if len(rl.hits) > rl.maxKeys {
		rl.evictLocked(now)
	}
	return true
}

// evictLocked bounds the limiter map. Called with the mutex held.
func (rl *rateLimiter) evictLocked(now time.Time) {
	for k, ts := range rl.hits {
		alive := ts[:0]
		for _, t := range ts {
			if now.Sub(t) < time.Hour {
				alive = append(alive, t)
			}
		}
		if len(alive) == 0 {
			delete(rl.hits, k)
		} else {
			rl.hits[k] = alive
		}
	}
	if len(rl.hits) <= rl.maxKeys {
		return
	}
	// Still over the cap: drop the half with the oldest last hit.
	type stamp struct {
		key string
		at  time.Time
	}
	all := make([]stamp, 0, len(rl.hits))
	for k, ts := range rl.hits {
		all = append(all, stamp{k, ts[len(ts)-1]})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
	for _, s := range all[:len(all)/2] {
		delete(rl.hits, s.key)
	}
}

// charge records a failed attempt for a key and reports whether the key is now
// at or over its limit. Unlike allow it only ever counts failures.
func (rl *rateLimiter) charge(key string, limit int, window time.Duration) bool {
	return !rl.allow(key, limit, window)
}

// peek reports whether key already reached limit inside window, without
// recording a new hit (used for per-account lockouts).
func (rl *rateLimiter) peek(key string, limit int, window time.Duration) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	n := 0
	for _, t := range rl.hits[key] {
		if now.Sub(t) < window {
			n++
		}
	}
	return n >= limit
}

// clear forgets a key, used to release a lockout after a success.
func (rl *rateLimiter) clear(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.hits, key)
}

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", a.routeAPI)
	mux.HandleFunc("/", a.serveSPA)
	return recoverMW(a.withSecurityHeaders(mux))
}

func recoverMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeErr(w, http.StatusInternalServerError, "Erreur interne du serveur.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; media-src 'self' https:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// withSecurityHeaders adds the browser-side defences. The CSP is the second
// line behind the HTML sanitiser because the SPA renders author HTML. HSTS is
// sent only when the request arrived over TLS (directly or through the trusted
// TLS-terminating proxy).
func (a *App) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		if r.TLS != nil || (a.trustedProxy != "" && r.Header.Get("X-Forwarded-Proto") == "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// routeAPI is the API dispatcher: explicit method + path checks, nothing
// implied by the client.
func (a *App) routeAPI(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/") // api/...
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		writeErr(w, http.StatusNotFound, "Route inconnue.")
		return
	}
	switch parts[1] {
	case "health":
		writeJSON(w, 200, map[string]string{"status": "ok", "mode_paiement": a.paymentMode()})
	case "auth":
		a.routeAuth(w, r, parts)
	case "me":
		a.routeMe(w, r, parts)
	case "plans":
		a.routePlans(w, r, parts)
	case "uploads":
		a.routeUploads(w, r, parts)
	case "files":
		a.routeFiles(w, r, parts)
	case "orders":
		a.routeOrders(w, r, parts)
	case "payments":
		a.routePayments(w, r, parts)
	case "master":
		a.routeMaster(w, r, parts)
	case "ratings":
		a.routeRatings(w, r, parts)
	case "comments":
		a.routeComments(w, r, parts)
	case "quiz":
		a.routeQuiz(w, r, parts)
	case "admin":
		a.routeAdmin(w, r, parts)
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

func seg(parts []string, i int) string {
	if i < len(parts) {
		return parts[i]
	}
	return ""
}

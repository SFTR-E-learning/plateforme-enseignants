package server

import (
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"plateforme/internal/security"
	"plateforme/internal/store"
)

var emailRe = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

var wilayas = map[string]bool{}

func init() {
	for _, w := range []string{
		"Adrar", "Chlef", "Laghouat", "Oum El Bouaghi", "Batna", "Béjaïa", "Biskra", "Béchar",
		"Blida", "Bouira", "Tamanrasset", "Tébessa", "Tlemcen", "Tiaret", "Tizi Ouzou", "Alger",
		"Djelfa", "Jijel", "Sétif", "Saïda", "Skikda", "Sidi Bel Abbès", "Annaba", "Chelghoum Laïd",
		"Constantine", "Médéa", "Mostaganem", "M'Sila", "Mascara", "Ouargla", "Oran", "El Bayadh",
		"Illizi", "Bordj Bou Arreridj", "Boumerdès", "El Tarf", "Tindouf", "Tissemsilt", "El Oued",
		"Khenchela", "Souk Ahras", "Tipaza", "Mila", "Aïn Defla", "Naâma", "Aïn Témouchent",
		"Ghardaïa", "Relizane", "Timimoun", "Bordj Badji Mokhtar", "Ouled Djellal",
		"Béni Abbès", "In Salah", "In Guezzam", "Touggourt", "Djanet", "El M'Ghair", "El Meniaa",
	} {
		wilayas[strings.ToLower(w)] = true
	}
}

type userView struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Phone      string `json:"phone,omitempty"`
	Wilaya     string `json:"wilaya,omitempty"`
	Bio        string `json:"bio,omitempty"`
	PayoutInfo string `json:"payout_info,omitempty"`
	TOTPOn     bool   `json:"totp_enabled"`
	CreatedAt  string `json:"created_at"`
}

func viewUser(u *store.User) *userView {
	return &userView{
		ID: u.ID, Email: u.Email, Name: u.Name, Role: u.Role, Phone: u.Phone,
		Wilaya: u.Wilaya, Bio: u.Bio, PayoutInfo: u.PayoutInfo,
		TOTPOn: u.TOTPEnabled, CreatedAt: u.CreatedAt.Format(time.RFC3339),
	}
}

// authPayload returns {token,user} for a fully authenticated session.
func (a *App) authPayload(w http.ResponseWriter, status int, u *store.User) {
	tok, err := a.issueToken(u, "", tokenTTL)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Erreur interne.")
		return
	}
	writeJSON(w, status, map[string]interface{}{"token": tok, "user": viewUser(u)})
}

func (a *App) routeAuth(w http.ResponseWriter, r *http.Request, parts []string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Methode non autorisee.")
		return
	}
	client := a.clientIP(r)
	switch seg(parts, 2) + "/" + seg(parts, 3) {
	case "signup/":
		a.handleSignup(w, r, client)
	case "login/":
		a.handleLogin(w, r, client)
	case "otp/verify":
		a.handleOTP(w, r, client)
	case "2fa/setup":
		a.handle2FASetup(w, r)
	case "2fa/confirm":
		a.handle2FAConfirm(w, r)
	case "2fa/reset":
		a.handle2FAReset(w, r)
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

// clientIP is the address rate limits key on. RemoteAddr is parsed with
// net.SplitHostPort so an IPv6 peer keeps its full address (splitting on ":"
// truncated "[::1]:8080" to "[", which merged every local v6 client into one
// bucket and let the others bypass the limiter). X-Forwarded-For is read only
// when TRUSTED_PROXY_IP is configured and the direct peer is that proxy or a
// loopback connection; the LAST entry is used, because that one was appended
// by our own proxy and a client cannot forge past it.
func (a *App) clientIP(r *http.Request) string {
	if a.trustedProxy != "" && a.peerIsTrusted(r) {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			parts := strings.Split(xf, ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
				return last
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return strings.Trim(strings.TrimSuffix(r.RemoteAddr, "]"), "[]")
}

// peerIsTrusted reports whether the direct TCP peer is the configured proxy.
func (a *App) peerIsTrusted(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	if host == a.trustedProxy {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (a *App) handleSignup(w http.ResponseWriter, r *http.Request, ip string) {
	if !a.rl.allow("signup:"+ip, 10, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, reessayez plus tard.")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"name"`
		Role     string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if a.admins[in.Email] {
		writeErr(w, http.StatusForbidden, "Cette adresse email est reservee a l'administration.")
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !emailRe.MatchString(in.Email) || len(in.Email) > 120 {
		writeErr(w, http.StatusBadRequest, "Adresse email invalide.")
		return
	}
	if len(in.Password) < 8 || len(in.Password) > 72 {
		writeErr(w, http.StatusBadRequest, "Le mot de passe doit contenir au moins 8 caracteres.")
		return
	}
	if in.Name == "" || len(in.Name) > 80 {
		writeErr(w, http.StatusBadRequest, "Nom invalide (1 a 80 caracteres).")
		return
	}
	if in.Role != "master_teacher" && in.Role != "teacher" {
		writeErr(w, http.StatusBadRequest, "Role invalide: master_teacher ou teacher.")
		return
	}
	if a.db.GetUserByEmail(in.Email) != nil {
		writeErr(w, http.StatusConflict, "Cette adresse email est deja utilisee.")
		return
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Erreur interne.")
		return
	}
	u := &store.User{
		ID: security.NewTokenID(), Email: in.Email, Name: in.Name,
		Role: in.Role, PassHash: hash, CreatedAt: time.Now().UTC(),
	}
	a.db.PutUser(u)
	a.db.Save()
	a.logActivity(u, "compte", "Inscription sur la plateforme.")
	a.authPayload(w, http.StatusCreated, u)
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request, ip string) {
	if !a.rl.allow("login:"+ip, 10, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, reessayez plus tard.")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	acctKey := "login-acct:" + email
	if a.rl.peek(acctKey, 5, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "Compte temporairement bloque apres plusieurs echecs. Reessayez plus tard.")
		return
	}
	u := a.db.GetUserByEmail(email)
	if u == nil || !security.VerifyPassword(u.PassHash, in.Password) {
		a.rl.charge(acctKey, 5, 10*time.Minute)
		writeErr(w, http.StatusUnauthorized, "Email ou mot de passe incorrect.")
		return
	}
	a.rl.clear(acctKey)
	if u.TOTPEnabled {
		chal, err := a.issueToken(u, "2fa", 5*time.Minute)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "Erreur interne.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"requires_2fa": true, "challenge": chal})
		return
	}
	a.logActivity(u, "connexion", "Connexion reussie.")
	a.authPayload(w, http.StatusOK, u)
}

func (a *App) handleOTP(w http.ResponseWriter, r *http.Request, ip string) {
	if !a.rl.allow("otp:"+ip, 10, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, reessayez plus tard.")
		return
	}
	var in struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	c := &Claims{}
	if err := security.VerifyJWT(a.secret, in.Challenge, c); err != nil || c.Purpose != "2fa" {
		writeErr(w, http.StatusUnauthorized, "Session invalide, reconnectez-vous.")
		return
	}
	acctKey := "otp-acct:" + c.Sub
	if a.rl.peek(acctKey, 5, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, reessayez plus tard.")
		return
	}
	u := a.db.GetUser(c.Sub)
	step, ok := int64(0), false
	if u != nil && u.TOTPEnabled {
		step, ok = security.ValidateTOTPStep(u.TOTPSecret, in.Code)
	}
	if u == nil || !u.TOTPEnabled || !ok || step <= u.TOTPLastStep {
		a.rl.charge(acctKey, 5, 10*time.Minute)
		writeErr(w, http.StatusUnauthorized, "Code de verification incorrect.")
		return
	}
	a.rl.clear(acctKey)
	u.TOTPLastStep = step
	a.db.PutUser(u)
	a.db.Save()
	a.logActivity(u, "connexion", "Connexion avec code 2FA.")
	a.authPayload(w, http.StatusOK, u)
}

func (a *App) handle2FASetup(w http.ResponseWriter, r *http.Request) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	if u.TOTPEnabled {
		writeErr(w, http.StatusBadRequest, "La double authentification est deja activee.")
		return
	}
	secret := security.NewTOTPSecret()
	u.TOTPSecret = secret
	u.TOTPLastStep = 0
	a.db.PutUser(u)
	a.db.Save()
	writeJSON(w, http.StatusOK, map[string]string{
		"secret":  secret,
		"otpauth": security.OTPAuthURL(secret, "PlateformeDZ", u.Email),
		"hint":    "Ajoutez ce compte dans votre application d'authentification (Google Authenticator, Aegis...), puis confirmez avec un code.",
	})
}

func (a *App) handle2FAConfirm(w http.ResponseWriter, r *http.Request) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	step, ok := security.ValidateTOTPStep(u.TOTPSecret, in.Code)
	if u.TOTPSecret == "" || !ok || step <= u.TOTPLastStep {
		writeErr(w, http.StatusBadRequest, "Code invalide, verifiez votre application.")
		return
	}
	u.TOTPLastStep = step
	u.TOTPEnabled = true
	a.db.PutUser(u)
	a.db.Save()
	a.logActivity(u, "securite", "Double authentification activee.")
	writeJSON(w, http.StatusOK, map[string]bool{"totp_enabled": true})
}

func (a *App) handle2FAReset(w http.ResponseWriter, r *http.Request) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	var in struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !security.VerifyPassword(u.PassHash, in.Password) {
		writeErr(w, http.StatusBadRequest, "Mot de passe incorrect.")
		return
	}
	step, ok := security.ValidateTOTPStep(u.TOTPSecret, in.Code)
	if !u.TOTPEnabled || !ok || step <= u.TOTPLastStep {
		writeErr(w, http.StatusBadRequest, "Code de verification incorrect.")
		return
	}
	u.TOTPEnabled = false
	u.TOTPSecret = ""
	u.TOTPLastStep = 0
	a.db.PutUser(u)
	a.db.Save()
	a.logActivity(u, "securite", "Double authentification desactivee.")
	writeJSON(w, http.StatusOK, map[string]bool{"totp_enabled": false})
}

func (a *App) routeMe(w http.ResponseWriter, r *http.Request, parts []string) {
	switch seg(parts, 2) {
	case "":
		a.handleMe(w, r)
	case "activity":
		a.handleActivity(w, r)
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		u := a.auth(w, r)
		if u == nil {
			return
		}
		writeJSON(w, http.StatusOK, viewUser(u))
	case http.MethodPut:
		u := a.auth(w, r)
		if u == nil {
			return
		}
		var in struct {
			Name       *string `json:"name"`
			Phone      *string `json:"phone"`
			Wilaya     *string `json:"wilaya"`
			Bio        *string `json:"bio"`
			PayoutInfo *string `json:"payout_info"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Name != nil {
			n := strings.TrimSpace(*in.Name)
			if n == "" || len(n) > 80 {
				writeErr(w, http.StatusBadRequest, "Nom invalide.")
				return
			}
			u.Name = n
		}
		if in.Phone != nil {
			p := strings.TrimSpace(*in.Phone)
			if len(p) > 20 {
				writeErr(w, http.StatusBadRequest, "Telephone invalide.")
				return
			}
			u.Phone = p
		}
		if in.Wilaya != nil {
			w2 := strings.TrimSpace(*in.Wilaya)
			if w2 != "" && !wilayas[strings.ToLower(w2)] {
				writeErr(w, http.StatusBadRequest, "Wilaya inconnue.")
				return
			}
			u.Wilaya = w2
		}
		if in.Bio != nil {
			b := Plain(*in.Bio)
			if len(b) > 800 {
				writeErr(w, http.StatusBadRequest, "Biographie trop longue (800 caracteres max).")
				return
			}
			u.Bio = b
		}
		if in.PayoutInfo != nil {
			pi := Plain(*in.PayoutInfo)
			if len(pi) > 300 {
				writeErr(w, http.StatusBadRequest, "Informations de paiement trop longues.")
				return
			}
			u.PayoutInfo = pi
		}
		a.db.PutUser(u)
		a.db.Save()
		a.logActivity(u, "profil", "Profil mis a jour.")
		writeJSON(w, http.StatusOK, viewUser(u))
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Methode non autorisee.")
	}
}

func (a *App) handleActivity(w http.ResponseWriter, r *http.Request) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	type ev struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
		At      string `json:"at"`
	}
	out := []ev{}
	for _, e := range a.db.ListActivities() {
		if e.UserID == u.ID {
			out = append(out, ev{Kind: e.Kind, Message: e.Message, At: e.CreatedAt.Format(time.RFC3339)})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

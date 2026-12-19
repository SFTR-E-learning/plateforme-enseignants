package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"plateforme/internal/security"
	"plateforme/internal/store"
)

const (
	commissionPct = 20
	minPayout     = 1500
)

func (a *App) paymentMode() string {
	if a.simPayments {
		return "simulation"
	}
	return "chargily"
}

// split returns commission (20%) and author share (80%) in whole DA.
func split(amount int) (int, int) {
	com := (amount*commissionPct + 50) / 100
	return com, amount - com
}

type orderView struct {
	ID          string `json:"id"`
	PlanID      string `json:"plan_id"`
	PlanTitle   string `json:"plan_title"`
	Amount      int    `json:"amount"`
	Commission  int    `json:"commission"`
	AuthorShare int    `json:"author_share"`
	Method      string `json:"method"`
	Status      string `json:"status"`
	ConfirmCode string `json:"confirm_code,omitempty"`
	CreatedAt   string `json:"created_at"`
	PaidAt      string `json:"paid_at,omitempty"`
	// Champs additionnels renseignes par les vues tableau de bord.
	MaterialsPreview int    `json:"materials_preview,omitempty"`
	HasQuiz          bool   `json:"has_quiz"`
	BuyerName        string `json:"buyer_name,omitempty"`
}

func (a *App) orderView(o *store.Order, withCode bool) *orderView {
	v := &orderView{
		ID: o.ID, PlanID: o.PlanID, Amount: o.Amount, Commission: o.Commission,
		AuthorShare: o.AuthorShare, Method: o.Method, Status: o.Status,
		CreatedAt: o.CreatedAt.Format(time.RFC3339),
	}
	if p := a.db.GetPlan(o.PlanID); p != nil {
		v.PlanTitle = p.Title
	}
	if !o.PaidAt.IsZero() {
		v.PaidAt = o.PaidAt.Format(time.RFC3339)
	}
	if withCode && o.Status == "pending_transfer" {
		v.ConfirmCode = o.ConfirmCode
	}
	return v
}

func (a *App) routeOrders(w http.ResponseWriter, r *http.Request, parts []string) {
	if r.Method == http.MethodGet {
		switch seg(parts, 2) {
		case "my":
			a.myOrders(w, r)
		case "sales":
			a.planSales(w, r)
		case "library":
			a.library(w, r)
		default:
			writeErr(w, http.StatusNotFound, "Route inconnue.")
		}
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Methode non autorisee.")
		return
	}
	switch seg(parts, 2) {
	case "":
		a.createOrder(w, r)
	case "simulate-pay":
		if seg(parts, 3) != "" {
			a.simulatePay(w, r, seg(parts, 3))
			return
		}
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	case "cancel":
		if seg(parts, 3) != "" {
			a.cancelOrder(w, r, seg(parts, 3))
			return
		}
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

func (a *App) createOrder(w http.ResponseWriter, r *http.Request) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	var in struct {
		PlanID string `json:"plan_id"`
		Method string `json:"method"`
	}
	if !decode(w, r, &in) {
		return
	}
	p := a.db.GetPlan(in.PlanID)
	if p == nil || p.Status != "published" {
		writeErr(w, http.StatusNotFound, "Fiche indisponible a l'achat.")
		return
	}
	if p.AuthorID == u.ID {
		writeErr(w, http.StatusBadRequest, "Vous ne pouvez pas acheter votre propre fiche.")
		return
	}
	if a.isPaidBuyer(u.ID, p.ID) {
		writeErr(w, http.StatusConflict, "Vous possedez deja cette fiche.")
		return
	}
	if in.Method != "chargily" && in.Method != "virement" {
		writeErr(w, http.StatusBadRequest, "Methode invalide: chargily ou virement.")
		return
	}
	com, share := split(p.Price)
	o := &store.Order{
		ID: security.NewTokenID(), BuyerID: u.ID, PlanID: p.ID, Amount: p.Price,
		Commission: com, AuthorShare: share, Method: in.Method,
		Status: "pending_transfer", CreatedAt: time.Now().UTC(),
	}
	created := map[string]interface{}{}
	switch in.Method {
	case "virement":
		o.ConfirmCode = security.NewNumericCode(6)
		created["instruction"] = "Versez le montant par virement, puis communiquez votre numero de commande et le code de confirmation a la plateforme."
	case "chargily":
		o.Status = "pending_payment"
		if a.simPayments {
			o.CheckoutID = "sim_" + security.NewCode(12)
			created["simulated"] = true
			created["notice"] = "Mode simulation actif (aucune cle Chargily configuree). Le paiement peut etre confirme pour la demo."
		} else {
			cid, payURL, err := a.chargilyCreateCheckout(o, p, u)
			if err != nil {
				writeErr(w, http.StatusBadGateway, "Le creer de la page de paiement Chargily a echoue. Reessayez plus tard.")
				return
			}
			o.CheckoutID = cid
			created["pay_url"] = payURL
		}
	}
	created["order"] = a.orderView(o, true)
	a.db.PutOrder(o)
	a.db.Save()
	a.logActivity(u, "commande", "Commande creee: "+p.Title)
	writeJSON(w, http.StatusCreated, created)
}

// simulatePay completes a Chargily order in simulation mode only.
func (a *App) simulatePay(w http.ResponseWriter, r *http.Request, orderID string) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	if !a.simPayments {
		writeErr(w, http.StatusForbidden, "La simulation est desactivee: une cle Chargily est configuree.")
		return
	}
	o := a.db.GetOrder(orderID)
	if o == nil || o.BuyerID != u.ID {
		writeErr(w, http.StatusNotFound, "Commande introuvable.")
		return
	}
	if o.Method != "chargily" || o.Status != "pending_payment" {
		writeErr(w, http.StatusBadRequest, "Cette commande ne peut pas etre simulee.")
		return
	}
	a.deliverOrder(o)
	a.db.Save()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"order": a.orderView(o, false), "delivered": true,
	})
}

func (a *App) cancelOrder(w http.ResponseWriter, r *http.Request, orderID string) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	o := a.db.GetOrder(orderID)
	if o == nil || (o.BuyerID != u.ID && !a.isAdmin(u)) {
		writeErr(w, http.StatusNotFound, "Commande introuvable.")
		return
	}
	if o.Status == "paid" || o.Status == "cancelled" {
		writeErr(w, http.StatusBadRequest, "Cette commande ne peut plus etre annulee.")
		return
	}
	o.Status = "cancelled"
	a.db.PutOrder(o)
	a.db.Save()
	writeJSON(w, http.StatusOK, a.orderView(o, false))
}

// deliverOrder marks an order paid and unlocks the plan for the buyer
// (idempotent). It records the 80/20 ledger entry.
func (a *App) deliverOrder(o *store.Order) {
	now := time.Now().UTC()
	paid, p, ok := a.db.UpdateOrder(o.ID, security.NewTokenID(), now)
	if !ok {
		return
	}
	if o != nil && o != paid {
		o.Status = paid.Status
		o.PaidAt = paid.PaidAt
	}
	if b := a.db.GetUser(paid.BuyerID); b != nil {
		a.logActivity(b, "achat", "Fiche livree: "+p.Title)
	}
	if m := a.db.GetUser(p.AuthorID); m != nil {
		a.logActivity(m, "vente", "Vente realisee: "+p.Title)
	}
}

// ------------------------------------------------------- Chargily client

func (a *App) chargilyCreateCheckout(o *store.Order, p *store.Plan, u *store.User) (string, string, error) {
	payload := map[string]interface{}{
		"payment_method_id": "EDAHABIA,CIB",
		"price":             o.Amount * 100, // centimes
		"currency":          "dzd",
		"billing_name":      u.Name,
		"billing_email":     u.Email,
		"products":          []map[string]interface{}{{"name": p.Title, "price": o.Amount * 100, "quantity": 1}},
		"success_url":       a.publicURL + "/mes-achats",
		"failure_url":       a.publicURL + "/fiche/" + p.ID,
		"webhook_url":       a.publicURL + "/api/payments/chargily/webhook",
		"checkout_endpoint": "success",
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, a.chargilyBase+"/v1/checkout", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.chargilyKey)
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode >= 300 {
		return "", "", &httpError{code: resp.StatusCode, body: string(raw)}
	}
	var out struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ID == "" {
		return "", "", &httpError{code: 0, body: "reponse Charge: JSON inattendu"}
	}
	return out.ID, out.URL, nil
}

type httpError struct {
	code int
	body string
}

func (e *httpError) Error() string { return "chargily: statut " + itoa(e.code) }

func itoa(n int) string {
	if n == 0 {
		return "inconnu"
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// POST /api/payments/chargily/webhook, HMAC verified, idempotent by checkout id.
func (a *App) routePayments(w http.ResponseWriter, r *http.Request, parts []string) {
	if seg(parts, 2) != "chargily" || seg(parts, 3) != "webhook" || r.Method != http.MethodPost {
		writeErr(w, http.StatusNotFound, "Route inconnue.")
		return
	}
	if a.simPayments {
		writeErr(w, http.StatusForbidden, "Webhook Charge indisponible en mode simulation.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Corps illisible.")
		return
	}
	mac := hmac.New(sha256.New, []byte(a.chargilyKey))
	mac.Write(raw)
	want := hex.EncodeToString(mac.Sum(nil))
	got := r.Header.Get("Signature")
	if got == "" {
		got = r.Header.Get("X-Signature")
	}
	if !constantTimeEqual(want, got) {
		writeErr(w, http.StatusUnauthorized, "Signature invalide.")
		return
	}
	var evt struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &evt); err != nil || evt.Data.Object.ID == "" {
		writeErr(w, http.StatusBadRequest, "Evenement invalide.")
		return
	}
	o := a.db.GetOrderByCheckoutID(evt.Data.Object.ID)
	if o == nil {
		writeJSON(w, http.StatusOK, map[string]bool{"received": true, "ignored": true})
		return
	}
	if o.Status == "paid" {
		writeJSON(w, http.StatusOK, map[string]bool{"received": true, "idempotent": true})
		return
	}
	if evt.Data.Object.Status == "paid" || evt.Type == "checkout.paid" {
		a.deliverOrder(o)
		a.db.Save()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"received": true, "status": o.Status})
}

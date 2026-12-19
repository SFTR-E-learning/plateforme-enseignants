package server

import (
	"crypto/subtle"
	"net/http"
	"sort"
	"strings"
	"time"

	"plateforme/internal/security"
	"plateforme/internal/store"
)

// ---------------------------------------------------------------- orders

func (a *App) myOrders(w http.ResponseWriter, r *http.Request) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	out := []map[string]interface{}{}
	for _, o := range a.db.ListOrders() {
		if o.BuyerID != u.ID {
			continue
		}
		v := a.orderView(o, true)
		if p := a.db.GetPlan(o.PlanID); p != nil {
			v.MaterialsPreview = len(p.Materials)
			v.HasQuiz = p.Quiz != nil && len(p.Quiz.Questions) > 0
		}
		out = append(out, map[string]interface{}{"order": v})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) planSales(w http.ResponseWriter, r *http.Request) {
	u := a.authRole(w, r, "master_teacher")
	if u == nil {
		return
	}
	myPlans := map[string]bool{}
	for _, p := range a.db.ListPlans() {
		if p.AuthorID == u.ID {
			myPlans[p.ID] = true
		}
	}
	out := []*orderView{}
	for _, o := range a.db.ListOrders() {
		if myPlans[o.PlanID] && o.Status == "paid" {
			v := a.orderView(o, false)
			if b := a.db.GetUser(o.BuyerID); b != nil {
				v.BuyerName = b.Name
			}
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PaidAt > out[j].PaidAt })
	writeJSON(w, http.StatusOK, out)
}

func (a *App) library(w http.ResponseWriter, r *http.Request) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	type libItem struct {
		Plan      *planView        `json:"plan"`
		OrderID   string           `json:"order_id"`
		Materials []store.Material `json:"materials"`
		Purchased string           `json:"purchased_at"`
	}
	items := []libItem{}
	for _, o := range a.db.ListOrders() {
		if o.BuyerID != u.ID || o.Status != "paid" {
			continue
		}
		p := a.db.GetPlan(o.PlanID)
		if p == nil {
			continue
		}
		v := a.planView(p, false)
		v.Unlocked = true
		items = append(items, libItem{Plan: v, OrderID: o.ID, Materials: p.Materials, Purchased: o.PaidAt.Format(time.RFC3339)})
	}
	writeJSON(w, http.StatusOK, items)
}

// ------------------------------------------------------------ finances

type payoutView struct {
	ID        string `json:"id"`
	Amount    int    `json:"amount"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	PaidAt    string `json:"paid_at,omitempty"`
}

func viewPayout(p *store.Payout) *payoutView {
	v := &payoutView{ID: p.ID, Amount: p.Amount, Status: p.Status, CreatedAt: p.CreatedAt.Format(time.RFC3339)}
	if !p.PaidAt.IsZero() {
		v.PaidAt = p.PaidAt.Format(time.RFC3339)
	}
	return v
}

// balance returns earned (80% ledger total), requested and available amounts.
func (a *App) balance(masterID string) (earned, requested, paidOut, available int) {
	for _, e := range a.db.ListLedger() {
		if e.MasterID == masterID {
			earned += e.Amount
		}
	}
	for _, p := range a.db.ListPayouts() {
		if p.MasterID != masterID {
			continue
		}
		switch p.Status {
		case "requested":
			requested += p.Amount
		case "paid":
			paidOut += p.Amount
		}
	}
	available = earned - requested - paidOut
	return
}

func (a *App) routeMaster(w http.ResponseWriter, r *http.Request, parts []string) {
	u := a.authRole(w, r, "master_teacher")
	if u == nil {
		return
	}
	switch seg(parts, 2) {
	case "stats":
		a.masterStats(w, r, u)
	case "ledger":
		a.masterLedger(w, r, u)
	case "payouts":
		if r.Method == http.MethodPost {
			a.requestPayout(w, r, u)
		} else {
			a.listPayouts(w, r, u)
		}
	case "analytics":
		a.masterAnalytics(w, r, u)
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

func (a *App) masterStats(w http.ResponseWriter, r *http.Request, u *store.User) {
	published, sales, revenue := 0, 0, 0
	type top struct {
		PlanID string `json:"plan_id"`
		Title  string `json:"title"`
		Sales  int    `json:"sales"`
		DA     int    `json:"earnings"`
	}
	tops := []top{}
	for _, p := range a.db.ListPlans() {
		if p.AuthorID != u.ID {
			continue
		}
		if p.Status == "published" {
			published++
		}
		sales += p.SalesCount
		tops = append(tops, top{PlanID: p.ID, Title: p.Title, Sales: p.SalesCount})
	}
	earned, requested, paidOut, available := a.balance(u.ID)
	revenue = earned
	for i := range tops {
		for _, e := range a.db.ListLedger() {
			if e.MasterID == u.ID && e.PlanID == tops[i].PlanID {
				tops[i].DA += e.Amount
			}
		}
	}
	sort.Slice(tops, func(i, j int) bool { return tops[i].DA > tops[j].DA })
	if len(tops) > 5 {
		tops = tops[:5]
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"published_plans": published, "sales_count": sales,
		"revenue_da": revenue, "earned_da": earned, "requested_da": requested,
		"paid_out_da": paidOut, "available_da": available,
		"top_plans": tops, "min_payout_da": minPayout, "commission_pct": commissionPct,
	})
}

func (a *App) masterLedger(w http.ResponseWriter, r *http.Request, u *store.User) {
	out := []map[string]interface{}{}
	for _, e := range a.db.ListLedger() {
		if e.MasterID != u.ID {
			continue
		}
		title := ""
		if p := a.db.GetPlan(e.PlanID); p != nil {
			title = p.Title
		}
		var gross, com int
		if o := a.db.GetOrder(e.OrderID); o != nil {
			gross, com = o.Amount, o.Commission
		}
		out = append(out, map[string]interface{}{
			"id": e.ID, "order_id": e.OrderID, "plan_title": title,
			"gross_da": gross, "commission_da": com, "net_da": e.Amount,
			"created_at": e.CreatedAt.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) listPayouts(w http.ResponseWriter, r *http.Request, u *store.User) {
	out := []*payoutView{}
	for _, p := range a.db.ListPayouts() {
		if p.MasterID == u.ID {
			out = append(out, viewPayout(p))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) requestPayout(w http.ResponseWriter, r *http.Request, u *store.User) {
	var in struct {
		Amount int `json:"amount"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Amount < minPayout {
		writeErr(w, http.StatusBadRequest, "Le seuil minimum de demande de versement est de 1 500 DA.")
		return
	}
	p := &store.Payout{
		ID: security.NewTokenID(), MasterID: u.ID, Amount: in.Amount,
		Status: "requested", BankInfo: u.PayoutInfo, CreatedAt: time.Now().UTC(),
	}
	if _, ok := a.db.AddPayoutAtomic(p); !ok {
		writeErr(w, http.StatusBadRequest, "Montant superieur a votre solde disponible.")
		return
	}
	a.db.Save()
	a.logActivity(u, "versement", "Demande de versement: "+itoa(in.Amount)+" DA.")
	writeJSON(w, http.StatusCreated, viewPayout(p))
}

func (a *App) masterAnalytics(w http.ResponseWriter, r *http.Request, u *store.User) {
	type monthRow struct {
		Month string `json:"month"`
		DA    int    `json:"revenue_da"`
		Sales int    `json:"sales"`
	}
	months := map[string]*monthRow{}
	byPlan := map[string]*struct {
		PlanID string `json:"plan_id"`
		Title  string `json:"title"`
		Sales  int    `json:"sales"`
		DA     int    `json:"revenue_da"`
	}{}
	for _, e := range a.db.ListLedger() {
		if e.MasterID != u.ID {
			continue
		}
		key := e.CreatedAt.Format("2006-01")
		if months[key] == nil {
			months[key] = &monthRow{Month: key}
		}
		months[key].DA += e.Amount
		months[key].Sales++
		title := ""
		if p := a.db.GetPlan(e.PlanID); p != nil {
			title = p.Title
		}
		if byPlan[e.PlanID] == nil {
			byPlan[e.PlanID] = &struct {
				PlanID string `json:"plan_id"`
				Title  string `json:"title"`
				Sales  int    `json:"sales"`
				DA     int    `json:"revenue_da"`
			}{PlanID: e.PlanID, Title: title}
		}
		byPlan[e.PlanID].Sales++
		byPlan[e.PlanID].DA += e.Amount
	}
	rows := []*monthRow{}
	for _, m := range months {
		rows = append(rows, m)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Month < rows[j].Month })
	plans := []*struct {
		PlanID string `json:"plan_id"`
		Title  string `json:"title"`
		Sales  int    `json:"sales"`
		DA     int    `json:"revenue_da"`
	}{}
	for _, p := range byPlan {
		plans = append(plans, p)
	}
	sort.Slice(plans, func(i, j int) bool { return plans[i].DA > plans[j].DA })
	writeJSON(w, http.StatusOK, map[string]interface{}{"by_month": rows, "by_plan": plans})
}

// ------------------------------------------------------------- admin

func (a *App) routeAdmin(w http.ResponseWriter, r *http.Request, parts []string) {
	u := a.auth(w, r)
	if u == nil {
		return
	}
	if !a.isAdmin(u) {
		writeErr(w, http.StatusForbidden, "Acces reserve a l'administration.")
		return
	}
	// POST /api/admin/transfers/{orderID}/confirm {code}
	// POST /api/admin/payouts/{payoutID}/paid
	// GET  /api/admin/pending
	kind, id, action := seg(parts, 2), seg(parts, 3), seg(parts, 4)
	switch {
	case kind == "transfers" && action == "confirm" && r.Method == http.MethodPost:
		o := a.db.GetOrder(id)
		if o == nil || o.Status != "pending_transfer" {
			writeErr(w, http.StatusNotFound, "Commande virement en attente introuvable.")
			return
		}
		var in struct {
			Code string `json:"code"`
		}
		if !decode(w, r, &in) {
			return
		}
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(in.Code)), []byte(o.ConfirmCode)) != 1 {
			writeErr(w, http.StatusBadRequest, "Code de confirmation incorrect.")
			return
		}
		a.deliverOrder(o)
		a.db.Save()
		writeJSON(w, http.StatusOK, map[string]interface{}{"order": a.orderView(o, false), "delivered": true})
	case kind == "payouts" && action == "paid" && r.Method == http.MethodPost:
		p := a.db.GetPayout(id)
		if p == nil || p.Status != "requested" {
			writeErr(w, http.StatusNotFound, "Demande de versement introuvable.")
			return
		}
		p.Status = "paid"
		p.PaidAt = time.Now().UTC()
		a.db.PutPayout(p)
		a.db.Save()
		if m := a.db.GetUser(p.MasterID); m != nil {
			a.logActivity(m, "versement", "Versement paye: "+itoa(p.Amount)+" DA.")
		}
		writeJSON(w, http.StatusOK, viewPayout(p))
	case kind == "pending" && r.Method == http.MethodGet:
		orders := []*orderView{}
		for _, o := range a.db.ListOrders() {
			if o.Status == "pending_transfer" {
				orders = append(orders, a.orderView(o, false))
			}
		}
		payouts := []*payoutView{}
		for _, p := range a.db.ListPayouts() {
			if p.Status == "requested" {
				payouts = append(payouts, viewPayout(p))
			}
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"transfers": orders, "payouts": payouts})
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

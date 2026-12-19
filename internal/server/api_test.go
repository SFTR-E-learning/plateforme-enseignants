package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"plateforme/internal/store"
)

// ---------------------------------------------------------------- helpers

type testApp struct {
	t   *testing.T
	srv *httptest.Server
	app *App
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	t.Setenv("CHARGILY_SECRET_KEY", "")
	t.Setenv("SIMULATE_PAYMENTS", "true")
	t.Setenv("SEED_DEMO", "true")
	t.Setenv("JWT_SECRET", "secret-de-test-plateforme")
	t.Setenv("ADMIN_EMAILS", "")
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "data", "db.json"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	a := NewApp(db, filepath.Join(dir, "data"))
	a.Seed()
	srv := httptest.NewServer(a.Routes())
	t.Cleanup(srv.Close)
	return &testApp{t: t, srv: srv, app: a}
}

// call performs one request. token may be empty. It returns the status code
// and the decoded JSON body (nil when the body is empty).
func (ta *testApp) call(method, path, token string, body interface{}) (int, map[string]interface{}) {
	ta.t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			ta.t.Fatalf("marshal: %v", err)
		}
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, ta.srv.URL+path, rdr)
	if err != nil {
		ta.t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ta.srv.Client().Do(req)
	if err != nil {
		ta.t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out map[string]interface{}
	dec := json.NewDecoder(resp.Body)
	_ = dec.Decode(&out)
	return resp.StatusCode, out
}

// callList performs a request and decodes a JSON array body.
func (ta *testApp) callList(method, path, token string, body interface{}) (int, []interface{}) {
	ta.t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, ta.srv.URL+path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ta.srv.Client().Do(req)
	if err != nil {
		ta.t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out []interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (ta *testApp) login(email, password string) string {
	ta.t.Helper()
	code, body := ta.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": email, "password": password,
	})
	if code != http.StatusOK {
		ta.t.Fatalf("login %s: status %d body %v", email, code, body)
	}
	tok, _ := body["token"].(string)
	if tok == "" {
		ta.t.Fatalf("login %s: jeton vide", email)
	}
	return tok
}

// raw performs a request without assuming a JSON body: it returns the status,
// the body as text and the Content-Type. Used for the static SPA checks.
func (ta *testApp) raw(method, path, token, body string) (int, string, string) {
	ta.t.Helper()
	req, err := http.NewRequest(method, ta.srv.URL+path, strings.NewReader(body))
	if err != nil {
		ta.t.Fatalf("request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ta.srv.Client().Do(req)
	if err != nil {
		ta.t.Fatalf("do %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	all, err := io.ReadAll(resp.Body)
	if err != nil {
		ta.t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, string(all), resp.Header.Get("Content-Type")
}

func num(v interface{}) int {
	f, _ := v.(float64)
	return int(f)
}

func obj(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

// ------------------------------------------------------------------ tests

// Un enseignant peut s'inscrire, se connecter, et ne peut jamais atteindre
// une route de master ni une route non authentifiee.
func TestAuthAndRoleIsolation(t *testing.T) {
	ta := newTestApp(t)

	code, body := ta.call(http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email": "nouveau.prof@lycee.dz", "password": "MotDePasse123!",
		"name": "Nouveau Prof", "role": "teacher",
	})
	if code != http.StatusCreated {
		t.Fatalf("signup: status %d body %v", code, body)
	}
	teacherTok, _ := body["token"].(string)
	if teacherTok == "" {
		t.Fatal("signup: jeton absent")
	}
	if role := obj(body["user"])["role"]; role != "teacher" {
		t.Fatalf("signup: role %v, attendu teacher", role)
	}

	// Un role inconnu est refuse.
	code, _ = ta.call(http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email": "faux.admin@lycee.dz", "password": "MotDePasse123!",
		"name": "Faux Admin", "role": "admin",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("signup role admin: status %d, attendu 400", code)
	}

	// Mot de passe trop court.
	code, _ = ta.call(http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email": "court@lycee.dz", "password": "court", "name": "Court", "role": "teacher",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("signup mot de passe court: status %d, attendu 400", code)
	}

	// Mauvais mot de passe.
	code, _ = ta.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "karim.boumediene@lycee.dz", "password": "mauvais",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("login invalide: status %d, attendu 401", code)
	}

	// Compte de demonstration.
	if tok := ta.login("karim.boumediene@lycee.dz", "Prof2025!"); tok == "" {
		t.Fatal("login karim: jeton vide")
	}

	// Un enseignant ne doit pas atteindre les routes master.
	code, _ = ta.call(http.MethodGet, "/api/master/stats", teacherTok, nil)
	if code != http.StatusForbidden {
		t.Fatalf("teacher sur /api/master/stats: status %d, attendu 403", code)
	}
	// Ni les routes d'administration.
	code, _ = ta.call(http.MethodGet, "/api/admin/pending", teacherTok, nil)
	if code != http.StatusForbidden {
		t.Fatalf("teacher sur /api/admin/pending: status %d, attendu 403", code)
	}
	// Sans jeton, une route privee repond 401.
	code, _ = ta.call(http.MethodGet, "/api/orders/library", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("library sans jeton: status %d, attendu 401", code)
	}
	// Un jeton falsifie est refuse.
	code, _ = ta.call(http.MethodGet, "/api/master/stats", teacherTok+"x", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("jeton falsifie: status %d, attendu 401", code)
	}
}

// Recherche, filtres, tri et pagination du catalogue.
func TestPlansSearchFilterSort(t *testing.T) {
	ta := newTestApp(t)

	code, body := ta.call(http.MethodGet, "/api/plans?page_size=50", "", nil)
	if code != http.StatusOK {
		t.Fatalf("liste: status %d", code)
	}
	items, _ := body["items"].([]interface{})
	if len(items) != 10 {
		t.Fatalf("catalogue: %d fiches publiees, attendu 10", len(items))
	}
	if total := num(body["total"]); total != 10 {
		t.Fatalf("total: %d, attendu 10", total)
	}

	// Filtre par niveau et par prix maximum.
	code, body = ta.call(http.MethodGet, "/api/plans?level=secondaire&max_price=900&page_size=50", "", nil)
	if code != http.StatusOK {
		t.Fatalf("filtre: status %d", code)
	}
	items, _ = body["items"].([]interface{})
	if len(items) == 0 {
		t.Fatal("filtre secondaire <= 900 DA: aucune fiche")
	}
	for _, it := range items {
		p := obj(it)
		if p["level"] != "secondaire" {
			t.Fatalf("filtre niveau: %v", p["level"])
		}
		if num(p["price"]) > 900 {
			t.Fatalf("filtre prix: %d", num(p["price"]))
		}
		if _, ok := p["content"]; ok {
			t.Fatal("le contenu payant ne doit pas fuiter dans la liste")
		}
	}

	// Tri par prix croissant.
	code, body = ta.call(http.MethodGet, "/api/plans?sort=price_asc&page_size=50", "", nil)
	if code != http.StatusOK {
		t.Fatalf("tri: status %d", code)
	}
	items, _ = body["items"].([]interface{})
	prev := -1
	for _, it := range items {
		p := num(obj(it)["price"])
		if p < prev {
			t.Fatalf("tri prix croissant casse: %d apres %d", p, prev)
		}
		prev = p
	}

	// Recherche par mot cle.
	code, body = ta.call(http.MethodGet, "/api/plans?q=grammaire", "", nil)
	if code != http.StatusOK {
		t.Fatalf("recherche: status %d", code)
	}
	items, _ = body["items"].([]interface{})
	if len(items) == 0 {
		t.Fatal("recherche grammaire: aucun resultat")
	}

	// Pagination.
	code, body = ta.call(http.MethodGet, "/api/plans?page=1&page_size=4", "", nil)
	if code != http.StatusOK {
		t.Fatalf("pagination: status %d", code)
	}
	items, _ = body["items"].([]interface{})
	if len(items) != 4 {
		t.Fatalf("page 1: %d fiches, attendu 4", len(items))
	}
	// Une fiche en brouillon n'est pas visible.
	code, _ = ta.call(http.MethodGet, "/api/plans/d1", "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("brouillon visible: status %d, attendu 404", code)
	}
}

// Achat, commission 80/20, livraison, quiz, notation et discussion.
func TestPurchaseDeliveryLedgerRatingQuiz(t *testing.T) {
	ta := newTestApp(t)

	// Un acheteur neuf, pour ne pas dependre des ventes deja en base.
	code, body := ta.call(http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email": "acheteur.demo@lycee.dz", "password": "Acheteur2025!",
		"name": "Acheteur Demo", "role": "teacher",
	})
	if code != http.StatusCreated {
		t.Fatalf("signup acheteur: status %d body %v", code, body)
	}
	buyer, _ := body["token"].(string)
	master := ta.login("amina.belkacem@plateforme.dz", "Maitre2025!")

	// Solde de depart du master, pour verifier le mouvement exact.
	_, statsBefore := ta.call(http.MethodGet, "/api/master/stats", master, nil)
	availableBefore := num(statsBefore["available_da"])
	earnedBefore := num(statsBefore["earned_da"])

	// p8 vaut 800 DA, auteur Amina, avec quiz de 3 questions.
	code, body = ta.call(http.MethodPost, "/api/orders", buyer, map[string]string{
		"plan_id": "p8", "method": "chargily",
	})
	if code != http.StatusCreated {
		t.Fatalf("commande: status %d body %v", code, body)
	}
	order := obj(body["order"])
	orderID, _ := order["id"].(string)
	if order["status"] != "pending_payment" {
		t.Fatalf("statut apres creation: %v", order["status"])
	}
	if num(order["amount"]) != 800 || num(order["commission"]) != 160 || num(order["author_share"]) != 640 {
		t.Fatalf("repartition: %v / %v / %v (attendu 800 / 160 / 640)",
			order["amount"], order["commission"], order["author_share"])
	}

	// Le contenu reste verrouille avant paiement.
	code, body = ta.call(http.MethodGet, "/api/plans/p8", buyer, nil)
	if code != http.StatusOK {
		t.Fatalf("detail p8: status %d", code)
	}
	if unlocked := obj(body["plan"])["unlocked"]; unlocked != false {
		t.Fatalf("fiche deverrouillee avant paiement: %v", unlocked)
	}

	// Paiement simule.
	code, body = ta.call(http.MethodPost, "/api/orders/simulate-pay/"+orderID, buyer, nil)
	if code != http.StatusOK {
		t.Fatalf("paiement simule: status %d body %v", code, body)
	}
	if st := obj(body["order"])["status"]; st != "paid" {
		t.Fatalf("statut apres paiement: %v", st)
	}
	if body["delivered"] != true {
		t.Fatalf("livraison: %v", body["delivered"])
	}

	// Payer deux fois n'est pas possible.
	code, _ = ta.call(http.MethodPost, "/api/orders/simulate-pay/"+orderID, buyer, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("double paiement: status %d, attendu 400", code)
	}

	// La fiche est deverrouillee et les supports sont livres.
	code, body = ta.call(http.MethodGet, "/api/plans/p8", buyer, nil)
	if code != http.StatusOK {
		t.Fatalf("detail p8 apres achat: status %d", code)
	}
	if obj(body["plan"])["unlocked"] != true {
		t.Fatal("fiche non deverrouillee apres paiement")
	}
	if c, _ := obj(body["plan"])["content"].(string); c == "" {
		t.Fatal("contenu vide apres paiement")
	}

	// La bibliotheque de l'acheteur contient la fiche.
	code, lib := ta.callList(http.MethodGet, "/api/orders/library", buyer, nil)
	if code != http.StatusOK || len(lib) != 1 {
		t.Fatalf("bibliotheque: status %d, %d elements", code, len(lib))
	}
	item := obj(lib[0])
	if obj(item["plan"])["id"] != "p8" {
		t.Fatalf("bibliotheque: fiche %v", obj(item["plan"])["id"])
	}
	if mats, _ := item["materials"].([]interface{}); len(mats) == 0 {
		t.Fatal("bibliotheque: aucun support livre")
	}

	// Le grand livre du master bouge de exactement 80 pour cent du prix.
	_, statsAfter := ta.call(http.MethodGet, "/api/master/stats", master, nil)
	availableAfter := num(statsAfter["available_da"])
	earnedAfter := num(statsAfter["earned_da"])
	if earnedAfter-earnedBefore != 640 {
		t.Fatalf("gains: +%d, attendu +640", earnedAfter-earnedBefore)
	}
	if availableAfter-availableBefore != 640 {
		t.Fatalf("solde disponible: +%d, attendu +640", availableAfter-availableBefore)
	}

	// La ligne de grand livre correspond a la vente.
	code, ledger := ta.callList(http.MethodGet, "/api/master/ledger", master, nil)
	if code != http.StatusOK {
		t.Fatalf("grand livre: status %d", code)
	}
	found := false
	for _, row := range ledger {
		r := obj(row)
		if r["order_id"] == orderID {
			found = true
			if num(r["gross_da"]) != 800 || num(r["commission_da"]) != 160 || num(r["net_da"]) != 640 {
				t.Fatalf("ligne de grand livre: %v / %v / %v",
					r["gross_da"], r["commission_da"], r["net_da"])
			}
		}
	}
	if !found {
		t.Fatalf("commande %s absente du grand livre", orderID)
	}

	// Quiz: 3 questions, 3 bonnes reponses.
	code, body = ta.call(http.MethodGet, "/api/quiz/p8", buyer, nil)
	if code != http.StatusOK {
		t.Fatalf("quiz: status %d body %v", code, body)
	}
	qs, _ := body["questions"].([]interface{})
	if len(qs) != 3 {
		t.Fatalf("quiz: %d questions, attendu 3", len(qs))
	}
	code, body = ta.call(http.MethodPost, "/api/quiz/p8/attempt", buyer, map[string]interface{}{
		"answers": []int{1, 2, 1},
	})
	if code != http.StatusOK {
		t.Fatalf("tentative quiz: status %d body %v", code, body)
	}
	if num(body["score"]) != 3 || num(body["total"]) != 3 {
		t.Fatalf("score: %v/%v, attendu 3/3", body["score"], body["total"])
	}

	// Une note est acceptee pour un acheteur.
	code, body = ta.call(http.MethodPost, "/api/ratings/p8", buyer, map[string]interface{}{
		"rating": 5, "comment": "Fiche claire et quiz utile.",
	})
	if code != http.StatusOK {
		t.Fatalf("note acheteur: status %d body %v", code, body)
	}
	// Un non acheteur ne peut pas noter.
	other := ta.login("sara.hamidi@college.dz", "Prof2025!")
	code, _ = ta.call(http.MethodPost, "/api/ratings/p3", other, map[string]interface{}{
		"rating": 1, "comment": "Je ne l'ai pas achetee.",
	})
	if code != http.StatusForbidden {
		t.Fatalf("note sans achat: status %d, attendu 403", code)
	}
	// Idem pour le quiz.
	code, _ = ta.call(http.MethodGet, "/api/quiz/p8", other, nil)
	if code != http.StatusForbidden {
		t.Fatalf("quiz sans achat: status %d, attendu 403", code)
	}

	// Discussion: commentaire ouvert aux acheteurs et a l'auteur.
	code, _ = ta.call(http.MethodPost, "/api/comments/p8", buyer, map[string]string{
		"body": "Question sur la troisieme regle.",
	})
	if code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("commentaire: status %d", code)
	}
	code, list := ta.callList(http.MethodGet, "/api/comments/p8", buyer, nil)
	if code != http.StatusOK || len(list) == 0 {
		t.Fatalf("liste commentaires: status %d, %d elements", code, len(list))
	}
}

// Seuil de versement, plafond de solde et paiement par virement avec code.
func TestPayoutThresholdsAndTransferAdmin(t *testing.T) {
	ta := newTestApp(t)
	master := ta.login("amina.belkacem@plateforme.dz", "Maitre2025!")
	admin := ta.login("admin@plateforme.dz", "Admin2025!")

	_, stats := ta.call(http.MethodGet, "/api/master/stats", master, nil)
	available := num(stats["available_da"])
	if available <= 0 {
		t.Fatalf("solde disponible du master de demonstration: %d", available)
	}
	if num(stats["min_payout_da"]) != 1500 || num(stats["commission_pct"]) != 20 {
		t.Fatalf("parametres: seuil %v, commission %v",
			stats["min_payout_da"], stats["commission_pct"])
	}

	// Sous le seuil de 1 500 DA.
	code, body := ta.call(http.MethodPost, "/api/master/payouts", master, map[string]int{"amount": 1000})
	if code != http.StatusBadRequest {
		t.Fatalf("versement sous le seuil: status %d body %v", code, body)
	}
	// Au dessus du solde.
	code, _ = ta.call(http.MethodPost, "/api/master/payouts", master, map[string]int{"amount": available + 10000})
	if code != http.StatusBadRequest {
		t.Fatalf("versement au dessus du solde: status %d, attendu 400", code)
	}
	// Demande valide.
	code, body = ta.call(http.MethodPost, "/api/master/payouts", master, map[string]int{"amount": 1500})
	if code != http.StatusCreated {
		t.Fatalf("versement valide: status %d body %v", code, body)
	}
	payoutID, _ := body["id"].(string)
	if body["status"] != "requested" {
		t.Fatalf("statut du versement: %v", body["status"])
	}
	// Le solde disponible baisse du montant demande.
	_, stats2 := ta.call(http.MethodGet, "/api/master/stats", master, nil)
	if got := num(stats2["available_da"]); got != available-1500 {
		t.Fatalf("solde apres demande: %d, attendu %d", got, available-1500)
	}
	// Un enseignant ne peut pas valider son propre versement.
	teacher := ta.login("karim.boumediene@lycee.dz", "Prof2025!")
	code, _ = ta.call(http.MethodPost, "/api/admin/payouts/"+payoutID+"/paid", teacher, nil)
	if code != http.StatusForbidden {
		t.Fatalf("validation par un enseignant: status %d, attendu 403", code)
	}
	// L'administration la marque payee, une seule fois.
	code, body = ta.call(http.MethodPost, "/api/admin/payouts/"+payoutID+"/paid", admin, nil)
	if code != http.StatusOK {
		t.Fatalf("validation du versement: status %d body %v", code, body)
	}
	code, _ = ta.call(http.MethodPost, "/api/admin/payouts/"+payoutID+"/paid", admin, nil)
	if code != http.StatusNotFound {
		t.Fatalf("double validation: status %d, attendu 404", code)
	}

	// Virement bancaire: commande en attente, code de confirmation, admin.
	code, body = ta.call(http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email": "virement.demo@lycee.dz", "password": "Virement2025!",
		"name": "Virement Demo", "role": "teacher",
	})
	if code != http.StatusCreated {
		t.Fatalf("signup virement: status %d body %v", code, body)
	}
	vbuyer, _ := body["token"].(string)

	code, body = ta.call(http.MethodPost, "/api/orders", vbuyer, map[string]string{
		"plan_id": "p2", "method": "virement",
	})
	if code != http.StatusCreated {
		t.Fatalf("commande virement: status %d body %v", code, body)
	}
	vorder := obj(body["order"])
	vorderID, _ := vorder["id"].(string)
	if vorder["status"] != "pending_transfer" {
		t.Fatalf("statut virement: %v", vorder["status"])
	}
	codeOK, _ := vorder["confirm_code"].(string)
	if len(codeOK) != 6 {
		t.Fatalf("code de confirmation: %q", vorder["confirm_code"])
	}

	// La livraison n'a pas lieu avant confirmation.
	code, body = ta.call(http.MethodGet, "/api/plans/p2", vbuyer, nil)
	if code != http.StatusOK || obj(body["plan"])["unlocked"] != false {
		t.Fatalf("fiche livree avant confirmation: %v", body["plan"])
	}

	// L'administration voit la commande en attente.
	code, pending := ta.call(http.MethodGet, "/api/admin/pending", admin, nil)
	if code != http.StatusOK {
		t.Fatalf("admin pending: status %d", code)
	}
	transfers, _ := pending["transfers"].([]interface{})
	if len(transfers) == 0 {
		t.Fatal("admin pending: aucun virement en attente")
	}

	// Mauvais code refuse, bon code accepte.
	code, _ = ta.call(http.MethodPost, "/api/admin/transfers/"+vorderID+"/confirm", admin,
		map[string]string{"code": "000000"})
	if code != http.StatusBadRequest {
		t.Fatalf("mauvais code: status %d, attendu 400", code)
	}
	code, body = ta.call(http.MethodPost, "/api/admin/transfers/"+vorderID+"/confirm", admin,
		map[string]string{"code": codeOK})
	if code != http.StatusOK {
		t.Fatalf("confirmation virement: status %d body %v", code, body)
	}
	code, body = ta.call(http.MethodGet, "/api/plans/p2", vbuyer, nil)
	if code != http.StatusOK || obj(body["plan"])["unlocked"] != true {
		t.Fatal("fiche non livree apres confirmation du virement")
	}
}

// Le pourcentage de commission est calcule de facon entiere et exacte.
func TestCommissionSplit(t *testing.T) {
	cases := []struct{ price, com, share int }{
		{800, 160, 640},
		{700, 140, 560},
		{1200, 240, 960},
		{300, 60, 240},
		{1500, 300, 1200},
	}
	for _, c := range cases {
		com, share := split(c.price)
		if com != c.com || share != c.share {
			t.Fatalf("split(%d) = %d / %d, attendu %d / %d", c.price, com, share, c.com, c.share)
		}
		if com+share != c.price {
			t.Fatalf("split(%d) ne conserve pas le total", c.price)
		}
	}
}

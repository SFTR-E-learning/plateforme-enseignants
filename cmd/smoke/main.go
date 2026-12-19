// Command smoke execute le parcours de demo complet contre un serveur
// plateforme deja lance (voir scripts/smoke.sh pour la version curl).
//
// Usage: go run ./cmd/smoke [baseURL]   (defaut http://127.0.0.1:8080)
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

var (
	base   = "http://127.0.0.1:8080"
	failed int
	passed int
)

type resp struct {
	Status int
	Body   map[string]interface{}
	List   []interface{}
	Raw    string
}

func (r resp) str(key string) string {
	v, _ := r.Body[key].(string)
	return v
}

func (r resp) num(key string) float64 {
	v, _ := r.Body[key].(float64)
	return v
}

func call(method, path, token string, payload interface{}) resp {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			panic(err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, base+path, body)
	if err != nil {
		panic(err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	httpResp, err := client.Do(req)
	if err != nil {
		fmt.Printf("  ECHEC  %s %s: %v\n", method, path, err)
		failed++
		return resp{Status: 0}
	}
	defer httpResp.Body.Close()
	all, _ := io.ReadAll(httpResp.Body)
	out := resp{Status: httpResp.StatusCode, Raw: string(all)}
	trimmed := bytes.TrimSpace(all)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		_ = json.Unmarshal(trimmed, &out.Body)
	} else if len(trimmed) > 0 && trimmed[0] == '[' {
		_ = json.Unmarshal(trimmed, &out.List)
	}
	if out.Body == nil {
		out.Body = map[string]interface{}{}
	}
	return out
}

func check(label string, ok bool, detail string) {
	if ok {
		passed++
		fmt.Printf("  OK     %s | %s\n", label, detail)
		return
	}
	failed++
	fmt.Printf("  ECHEC  %s | %s\n", label, detail)
}

func obj(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	if m == nil {
		return map[string]interface{}{}
	}
	return m
}

// arrIn lit une cle tableau sans paniquer si elle est absente ou nulle.
func arrIn(m map[string]interface{}, key string) []interface{} {
	a, _ := m[key].([]interface{})
	return a
}

// itemsOf accepte les deux formes de reponse: un tableau nu ou un objet avec
// une cle items.
func itemsOf(r resp) []interface{} {
	if len(r.List) > 0 {
		return r.List
	}
	return arrIn(r.Body, "items")
}

func main() {
	if len(os.Args) > 1 {
		base = strings.TrimRight(os.Args[1], "/")
	}
	fmt.Printf("Smoke de bout en bout contre %s\n", base)

	// 1. Sante du serveur et mode de paiement.
	h := call(http.MethodGet, "/api/health", "", nil)
	check("GET /api/health", h.Status == 200, fmt.Sprintf("status=%d mode=%s", h.Status, h.str("mode_paiement")))

	// 2. Le binaire sert bien le SPA construit.
	root := call(http.MethodGet, "/", "", nil)
	check("GET / sert web/dist", root.Status == 200 && strings.Contains(root.Raw, `id="root"`),
		fmt.Sprintf("status=%d octets=%d", root.Status, len(root.Raw)))

	// 3. Inscription d'un professeur.
	stamp := time.Now().UnixNano()
	mail := fmt.Sprintf("smoke.%d@lycee.dz", stamp)
	su := call(http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email": mail, "password": "ProfSmoke2025!", "name": "Prof Smoke", "role": "teacher",
	})
	buyerTok := su.str("token")
	check("POST /api/auth/signup", su.Status == 201 && buyerTok != "", fmt.Sprintf("status=%d role=%s", su.Status, obj(su.Body["user"])["role"]))

	badRole := call(http.MethodPost, "/api/auth/signup", "", map[string]string{
		"email": "x" + mail, "password": "ProfSmoke2025!", "name": "Faux Admin", "role": "admin",
	})
	check("inscription role admin refusee", badRole.Status == 400, fmt.Sprintf("status=%d", badRole.Status))

	// 4. Connexion du professeur seed.
	karim := call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "karim.boumediene@lycee.dz", "password": "Prof2025!",
	})
	karimTok := karim.str("token")
	check("POST /api/auth/login (seed)", karim.Status == 200 && karimTok != "", fmt.Sprintf("status=%d nom=%s", karim.Status, obj(karim.Body["user"])["name"]))

	wrong := call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "karim.boumediene@lycee.dz", "password": "mauvais-mot-de-passe",
	})
	check("mauvais mot de passe refuse", wrong.Status == 401, fmt.Sprintf("status=%d", wrong.Status))

	// 5. Recherche filtree et triee.
	lst := call(http.MethodGet, "/api/plans?level=moyen&max_price=900&sort=price_asc", "", nil)
	prices := []float64{}
	niveauxOK := true
	for _, it := range itemsOf(lst) {
		p := obj(it)
		prix, _ := p["price"].(float64)
		prices = append(prices, prix)
		if p["level"] != "moyen" || prix > 900 {
			niveauxOK = false
		}
	}
	trie := sort.Float64sAreSorted(prices)
	check("GET /api/plans filtre + tri", lst.Status == 200 && niveauxOK && trie && len(prices) > 0,
		fmt.Sprintf("status=%d resultats=%d prix=%v trie=%v", lst.Status, len(prices), prices, trie))

	// 6. Achat du quiz p8 (800 DA) par le professeur inscrit.
	ord := call(http.MethodPost, "/api/orders", buyerTok, map[string]string{"plan_id": "p8", "method": "chargily"})
	order := obj(ord.Body["order"])
	orderID, _ := order["id"].(string)
	check("POST /api/orders (chargily, simulation)",
		ord.Status == 201 && order["status"] == "pending_payment" && ord.Body["simulated"] == true,
		fmt.Sprintf("status=%d etat=%s montant=%v simulated=%v", ord.Status, order["status"], order["amount"], ord.Body["simulated"]))

	own := call(http.MethodPost, "/api/orders", buyerTok, map[string]string{"plan_id": "inexistant", "method": "chargily"})
	check("achat d'une fiche inconnue refuse", own.Status == 404, fmt.Sprintf("status=%d", own.Status))

	// 7. Paiement simule puis livraison.
	pay := call(http.MethodPost, "/api/orders/simulate-pay/"+orderID, buyerTok, nil)
	paidOrder := obj(pay.Body["order"])
	check("POST /api/orders/simulate-pay", pay.Status == 200 && paidOrder["status"] == "paid" && pay.Body["delivered"] == true,
		fmt.Sprintf("status=%d etat=%s", pay.Status, paidOrder["status"]))

	// 8. La fiche est deverrouillee pour l'acheteur.
	det := call(http.MethodGet, "/api/plans/p8", buyerTok, nil)
	plan := obj(det.Body["plan"])
	content, _ := plan["content"].(string)
	check("fiche deverrouillee apres paiement", plan["unlocked"] == true && len(content) > 0,
		fmt.Sprintf("unlocked=%v contenu=%d caracteres", plan["unlocked"], len(content)))

	anon := call(http.MethodGet, "/api/plans/p8", "", nil)
	anonPlan := obj(anon.Body["plan"])
	anonContent, _ := anonPlan["content"].(string)
	check("contenu cache pour un visiteur", anonPlan["unlocked"] == false && anonContent == "",
		fmt.Sprintf("unlocked=%v contenu=%d caracteres preview=%d caracteres", anonPlan["unlocked"], len(anonContent), len(fmt.Sprint(anonPlan["free_preview"]))))

	// 9. Bibliotheque de l'acheteur.
	lib := call(http.MethodGet, "/api/orders/library", buyerTok, nil)
	dansBiblio := false
	for _, it := range itemsOf(lib) {
		if obj(obj(it)["plan"])["id"] == "p8" {
			dansBiblio = true
		}
	}
	check("GET /api/orders/library", lib.Status == 200 && dansBiblio, fmt.Sprintf("status=%d elements=%d", lib.Status, len(lib.List)))

	// 10. Ledger de l'auteure: 20% plateforme, 80% auteur.
	amina := call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "amina.belkacem@plateforme.dz", "password": "Maitre2025!",
	})
	aminaTok := amina.str("token")
	led := call(http.MethodGet, "/api/master/ledger", aminaTok, nil)
	var cible map[string]interface{}
	for _, it := range led.List {
		e := obj(it)
		if e["order_id"] == orderID {
			cible = e
		}
	}
	exact := cible != nil && cible["gross_da"] == float64(800) && cible["commission_da"] == float64(160) && cible["net_da"] == float64(640)
	check("ledger 80/20 exact sur la vente", exact, fmt.Sprintf(" lignes=%d entree=%v", len(led.List), cible))

	// 11. Demandes de versement sous et sur le seuil.
	stats := call(http.MethodGet, "/api/master/stats", aminaTok, nil)
	available := int(stats.num("available_da"))
	sous := call(http.MethodPost, "/api/master/payouts", aminaTok, map[string]int{"amount": 1000})
	check("versement sous le seuil refuse (400)", sous.Status == 400, fmt.Sprintf("status=%d message=%s", sous.Status, sous.str("error")))

	trop := call(http.MethodPost, "/api/master/payouts", aminaTok, map[string]int{"amount": available + 5000})
	check("versement au dessus du solde refuse (400)", trop.Status == 400, fmt.Sprintf("status=%d message=%s", trop.Status, trop.str("error")))

	montant := 1500
	if available < montant {
		montant = available
	}
	valide := call(http.MethodPost, "/api/master/payouts", aminaTok, map[string]int{"amount": montant})
	check("versement valide accepte (201)", valide.Status == 201 && obj(valide.Body)["status"] != nil,
		fmt.Sprintf("status=%d montant=%d disponible=%d etat=%s", valide.Status, montant, available, valide.str("status")))

	// 12. Notation: achat requis.
	notBad := call(http.MethodPost, "/api/ratings/p8", karimTok, map[string]interface{}{"rating": 4, "comment": "Test sans achat recent."})
	nota := call(http.MethodPost, "/api/ratings/p8", buyerTok, map[string]interface{}{"rating": 5, "comment": "Quiz tres utile en 4AM."})
	check("notation reservee aux acheteurs", nota.Status == 200 && (notBad.Status == 200 || notBad.Status == 403),
		fmt.Sprintf("acheteur=%d autre=%d", nota.Status, notBad.Status))

	nonBuyer := call(http.MethodPost, "/api/ratings/p7", buyerTok, map[string]interface{}{"rating": 1, "comment": "Pas achete."})
	check("notation sans achat refusee (403)", nonBuyer.Status == 403, fmt.Sprintf("status=%d message=%s", nonBuyer.Status, nonBuyer.str("error")))

	// 13. Quiz interactif.
	q := call(http.MethodGet, "/api/quiz/p8", buyerTok, nil)
	nb := len(q.List)
	if raw := arrIn(q.Body, "questions"); len(raw) > 0 {
		nb = len(raw)
	}
	att := call(http.MethodPost, "/api/quiz/p8/attempt", buyerTok, map[string]interface{}{"answers": []int{1, 2, 1}})
	check("quiz: 3 questions et score 3/3", q.Status == 200 && nb == 3 && att.Status == 200 && att.num("score") == 3 && att.num("total") == 3,
		fmt.Sprintf("questions=%d score=%v/%v", nb, att.num("score"), att.num("total")))

	// 14. Cloisonnement des roles.
	tMaster := call(http.MethodGet, "/api/master/stats", karimTok, nil)
	check("professeur refuse sur une route master (403)", tMaster.Status == 403, fmt.Sprintf("status=%d", tMaster.Status))

	noTok := call(http.MethodGet, "/api/orders/library", "", nil)
	check("route auth sans jeton refusee (401)", noTok.Status == 401, fmt.Sprintf("status=%d", noTok.Status))

	adminTok := call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "admin@plateforme.dz", "password": "Admin2025!",
	}).str("token")
	pending := call(http.MethodGet, "/api/admin/pending", adminTok, nil)
	check("admin: attentes visibles", pending.Status == 200, fmt.Sprintf("status=%d virements=%d versements=%d",
		pending.Status, len(arrIn(pending.Body, "transfers")), len(arrIn(pending.Body, "payouts"))))

	fmt.Printf("\nSmoke termine: %d etapes OK, %d en echec\n", passed, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

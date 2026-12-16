package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plateforme/internal/store"
)

// uploadMultipart envoie un fichier dans le champ "file" de /api/uploads.
func uploadMultipart(ta *testApp, token, filename string, data []byte) (int, map[string]interface{}) {
	ta.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		ta.t.Fatalf("multipart: %v", err)
	}
	if _, err := fw.Write(data); err != nil {
		ta.t.Fatalf("multipart write: %v", err)
	}
	if err := mw.Close(); err != nil {
		ta.t.Fatalf("multipart close: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, ta.srv.URL+"/api/uploads", &buf)
	if err != nil {
		ta.t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := ta.srv.Client().Do(req)
	if err != nil {
		ta.t.Fatalf("upload: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]interface{}{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

// Un second auteur ne peut ni rattacher ni telecharger le fichier d'un autre.
func TestSecondAuthorCannotAttachOrDownloadMaterial(t *testing.T) {
	ta := newTestApp(t)
	amina := ta.login("amina.belkacem@plateforme.dz", "Maitre2025!")
	sofiane := ta.login("sofiane.merabet@plateforme.dz", "Maitre2025!")

	ta.app.db.PutFileMeta(&store.FileMeta{
		ID: "file-amina-idor", OwnerID: "u-amina", OrigName: "fiche.pdf",
		Stored: "file-amina-idor.pdf", Ext: "pdf", Size: 12, CreatedAt: time.Now().UTC(),
	})

	mat := []map[string]interface{}{{"file_id": "file-amina-idor", "name": "fiche.pdf", "size": 12, "ext": "pdf"}}
	// Sofiane tente de rattacher le fichier d'Amina a sa propre fiche.
	code, body := ta.call(http.MethodPost, "/api/plans", sofiane, map[string]interface{}{
		"title": "Tentative de rattachement", "subject": "Anglais", "level": "moyen",
		"year": "2", "price": 500, "content": "<p>Essai.</p>", "materials": mat,
	})
	if code != http.StatusCreated {
		t.Fatalf("creation de fiche: %d %v", code, body)
	}
	pid, _ := body["id"].(string)
	if p := ta.app.db.GetPlan(pid); p == nil || len(p.Materials) != 0 {
		t.Fatalf("le fichier d'un autre auteur a ete rattache: %+v", p)
	}

	// L'auteur reste libre de rattacher son propre fichier.
	code, body = ta.call(http.MethodPost, "/api/plans", amina, map[string]interface{}{
		"title": "Fiche legitime", "subject": "Anglais", "level": "moyen",
		"year": "2", "price": 500, "content": "<p>Legitime.</p>", "materials": mat,
	})
	if code != http.StatusCreated {
		t.Fatalf("creation de fiche par l'auteur: %d %v", code, body)
	}
	if p := ta.app.db.GetPlan(body["id"].(string)); p == nil || len(p.Materials) != 1 {
		t.Fatalf("l'auteur ne peut plus rattacher son propre fichier: %+v", p)
	}

	// Sofiane ne peut pas telecharger le fichier d'Amina.
	code, _ = ta.call(http.MethodGet, "/api/files/file-amina-idor", sofiane, nil)
	if code != http.StatusForbidden {
		t.Fatalf("telechargement par un autre auteur: %d, attendu 403", code)
	}

	// Un acheteur d'une fiche qui cite le fichier sans en etre l'auteur n'y a
	// pas acces non plus: "fiche publiee qui reference le fichier" ne suffit pas.
	ta.app.db.PutFileMeta(&store.FileMeta{
		ID: "file-nadia-idor", OwnerID: "u-nadia", OrigName: "x.pdf",
		Stored: "file-nadia-idor.pdf", Ext: "pdf", Size: 5, CreatedAt: time.Now().UTC(),
	})
	ta.app.db.PutPlan(&store.Plan{
		ID: "p-idor-ref", AuthorID: "u-sofiane", Title: "Reference indue",
		Status: "published", Price: 100, CreatedAt: time.Now().UTC(),
		Materials: []store.Material{{FileID: "file-nadia-idor", Name: "x.pdf", Size: 5, Ext: "pdf"}},
	})
	ta.app.db.PutOrder(&store.Order{
		ID: "o-idor-ref", BuyerID: "u-karim", PlanID: "p-idor-ref",
		Amount: 100, AuthorShare: 80, Status: "paid", CreatedAt: time.Now().UTC(),
	})
	karim := ta.login("karim.boumediene@lycee.dz", "Prof2025!")
	code, _ = ta.call(http.MethodGet, "/api/files/file-nadia-idor", karim, nil)
	if code != http.StatusForbidden {
		t.Fatalf("acheteur d'une fiche qui cite le fichier: %d, attendu 403", code)
	}
}

// Le compteur d'echecs par compte verrouille le compte apres N essais.
func TestLoginPerAccountLockout(t *testing.T) {
	ta := newTestApp(t)
	email := "karim.boumediene@lycee.dz"
	for i := 0; i < 5; i++ {
		code, _ := ta.call(http.MethodPost, "/api/auth/login", "", map[string]string{
			"email": email, "password": "mauvais-mot-de-passe",
		})
		if code != http.StatusUnauthorized {
			t.Fatalf("echec %d: %d, attendu 401", i+1, code)
		}
	}
	// Le bon mot de passe est refuse tant que le compte est verrouille.
	code, _ := ta.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": email, "password": "Prof2025!",
	})
	if code != http.StatusTooManyRequests {
		t.Fatalf("compte verrouille: %d, attendu 429", code)
	}
	// Un autre compte n'est pas affecte.
	other, _ := ta.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "sara.hamidi@college.dz", "password": "Prof2025!",
	})
	if other != http.StatusOK {
		t.Fatalf("autre compte bloque: %d, attendu 200", other)
	}
}

// Sans cle Chargily ni SIMULATE_PAYMENTS=true, le demarrage est refuse.
func TestBootRefusedWithoutPaymentConfig(t *testing.T) {
	t.Setenv("CHARGILY_SECRET_KEY", "")
	t.Setenv("SIMULATE_PAYMENTS", "")
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "data", "db.json"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	app := NewApp(db, filepath.Join(dir, "data"))
	err = app.ValidateBoot()
	if err == nil {
		t.Fatal("demarrage accepte sans aucun mode de paiement")
	}
	if !strings.Contains(err.Error(), "CHARGILY_SECRET_KEY") || !strings.Contains(err.Error(), "SIMULATE_PAYMENTS") {
		t.Fatalf("message de refus peu clair: %v", err)
	}
	t.Setenv("SIMULATE_PAYMENTS", "true")
	dir2 := t.TempDir()
	db2, err := store.Open(filepath.Join(dir2, "data", "db.json"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	app2 := NewApp(db2, filepath.Join(dir2, "data"))
	if err := app2.ValidateBoot(); err != nil {
		t.Fatalf("simulation explicite refusee: %v", err)
	}
}

// Le jeu de demonstration n'est insere que si SEED_DEMO=true.
func TestSeedSkippedWithoutSeedDemo(t *testing.T) {
	t.Setenv("CHARGILY_SECRET_KEY", "")
	t.Setenv("SIMULATE_PAYMENTS", "true")
	t.Setenv("SEED_DEMO", "")
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "data", "db.json"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	app := NewApp(db, filepath.Join(dir, "data"))
	app.Seed()
	if n := len(app.db.ListUsers()); n != 0 {
		t.Fatalf("seed sans SEED_DEMO: %d comptes inseres", n)
	}
	t.Setenv("SEED_DEMO", "true")
	app.Seed()
	if n := len(app.db.ListUsers()); n == 0 {
		t.Fatal("seed avec SEED_DEMO=true n'a insere aucun compte")
	}
}

// Le snapshot JSON est ecrit en 0600 dans un dossier de donnees en 0700.
func TestSnapshotPermissions0600(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	dbPath := filepath.Join(dataDir, "db.json")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if err := db.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat snapshot: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("snapshot en %o, attendu 0600", perm)
	}
	dinfo, err := os.Stat(dataDir)
	if err != nil {
		t.Fatalf("stat dossier: %v", err)
	}
	if perm := dinfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("dossier de donnees en %o, attendu 0700", perm)
	}
}

// Un corps de requete au-dela de la limite est refuse avant le parsing.
func TestOversizedUploadBodyRejected(t *testing.T) {
	ta := newTestApp(t)
	tok := ta.login("amina.belkacem@plateforme.dz", "Maitre2025!")
	ta.app.MaxUploadSize = 1024
	big := bytes.Repeat([]byte("A"), 200*1024)
	before, _ := os.ReadDir(ta.app.uploadsDir)
	code, _ := uploadMultipart(ta, tok, "trop-gros.pdf", big)
	if code != http.StatusRequestEntityTooLarge {
		t.Fatalf("corps surdimensionne: %d, attendu 413", code)
	}
	after, _ := os.ReadDir(ta.app.uploadsDir)
	if len(after) != len(before) {
		t.Fatalf("des fichiers ont ete ecrits malgre le refus: %d -> %d", len(before), len(after))
	}
}

// La reponse du SPA porte une CSP stricte et les en-tetes de securite.
func TestCSPHeaderOnSPAResponse(t *testing.T) {
	ta := newTestApp(t)
	resp, err := ta.srv.Client().Get(ta.srv.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer resp.Body.Close()
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") {
		t.Fatalf("CSP absente ou trop large: %q", csp)
	}
	if strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("CSP autorise unsafe-eval: %q", csp)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("nosniff manquant: %q", resp.Header.Get("X-Content-Type-Options"))
	}
}

// Le fil de commentaires d'un brouillon reste invisible aux autres.
func TestDraftCommentsHiddenFromAnonymous(t *testing.T) {
	ta := newTestApp(t)
	amina := ta.login("amina.belkacem@plateforme.dz", "Maitre2025!")
	code, body := ta.call(http.MethodPost, "/api/plans", amina, map[string]interface{}{
		"title": "Brouillon prive", "subject": "Anglais", "level": "moyen",
		"year": "2", "price": 100, "content": "<p>Brouillon.</p>",
	})
	if code != http.StatusCreated {
		t.Fatalf("creation du brouillon: %d %v", code, body)
	}
	pid, _ := body["id"].(string)
	if c, _, _ := ta.raw(http.MethodGet, "/api/comments/"+pid, "", ""); c != http.StatusNotFound {
		t.Fatalf("commentaires d'un brouillon visibles anonymement: %d, attendu 404", c)
	}
	sofiane := ta.login("sofiane.merabet@plateforme.dz", "Maitre2025!")
	if c, _, _ := ta.raw(http.MethodGet, "/api/comments/"+pid, sofiane, ""); c != http.StatusNotFound {
		t.Fatalf("commentaires d'un brouillon visibles par un autre: %d, attendu 404", c)
	}
	if c, _, _ := ta.raw(http.MethodGet, "/api/comments/"+pid, amina, ""); c != http.StatusOK {
		t.Fatalf("l'auteur ne voit pas son propre fil: %d, attendu 200", c)
	}
}

// Le sanitisateur retire les URL protocol-relative, le rel de l'auteur et
// n'desescape plus les entites apres la suppression des balises.
func TestSanitizerProtocolRelativeAndRel(t *testing.T) {
	for _, in := range []string{
		`<a href="//evil.example/x">lien</a>`,
		`<a href="/\evil.example">lien</a>`,
		`<img src="//evil.example/p.png">`,
	} {
		out := SanitizeHTML(in)
		if strings.Contains(out, "evil.example") {
			t.Fatalf("URL protocol-relative conservee: %s -> %s", in, out)
		}
	}
	out := SanitizeHTML(`<a href="https://exemple.dz" rel="opener">lien</a>`)
	if strings.Contains(out, "opener") && !strings.Contains(out, "noopener") {
		t.Fatalf("rel de l'auteur conserve: %s", out)
	}
	if strings.Contains(out, `rel="opener"`) || strings.Contains(out, "rel=\"opener ") {
		t.Fatalf("rel de l'auteur conserve: %s", out)
	}
	if !strings.Contains(out, "noopener noreferrer") {
		t.Fatalf("rel securise absent: %s", out)
	}
	if p := Plain("&lt;script&gt;alert(1)&lt;/script&gt;"); strings.Contains(p, "<script>") {
		t.Fatalf("entites desechappees en balises: %s", p)
	}
	if p := Plain("<b>gras</b>"); p != "gras" {
		t.Fatalf("Plain ne retire plus les balises: %q", p)
	}
}

package server

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"plateforme/internal/security"
	"plateforme/internal/store"
)

// ------------------------------------------------------------- plan views

type planView struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	Subject     string           `json:"subject"`
	Level       string           `json:"level"`
	Year        string           `json:"year"`
	Topic       string           `json:"topic"`
	Objective   string           `json:"objective"`
	Tags        []string         `json:"tags"`
	Price       int              `json:"price"`
	FreePreview string           `json:"free_preview"`
	Content     string           `json:"content,omitempty"`
	Status      string           `json:"status"`
	AuthorID    string           `json:"author_id"`
	AuthorName  string           `json:"author_name"`
	UpdatedAt   string           `json:"updated_at"`
	RatingAvg   float64          `json:"rating_avg"`
	RatingCount int              `json:"rating_count"`
	SalesCount  int              `json:"sales_count"`
	Unlocked    bool             `json:"unlocked"`
	HasQuiz     bool             `json:"has_quiz"`
	Materials   []store.Material `json:"materials"`
}

func (a *App) authorName(id string) string {
	if u := a.db.GetUser(id); u != nil {
		return u.Name
	}
	return "Auteur inconnu"
}

func ratingAvg(p *store.Plan) float64 {
	if p.RatingCount == 0 {
		return 0
	}
	return float64(p.RatingSum) / float64(p.RatingCount)
}

// isPaidBuyer reports whether user already got this plan through a paid order.
func (a *App) isPaidBuyer(userID, planID string) bool {
	for _, o := range a.db.ListOrders() {
		if o.BuyerID == userID && o.PlanID == planID && o.Status == "paid" {
			return true
		}
	}
	return false
}

// canSeeFull: owner, admin or paid buyer can read the full content and quiz.
func (a *App) canSeeFull(u *store.User, p *store.Plan) bool {
	if u == nil {
		return false
	}
	return a.isAdmin(u) || p.AuthorID == u.ID || a.isPaidBuyer(u.ID, p.ID)
}

func (a *App) planView(p *store.Plan, full bool) *planView {
	return &planView{
		ID: p.ID, Title: p.Title, Subject: p.Subject, Level: p.Level, Year: p.Year,
		Topic: p.Topic, Objective: p.Objective, Tags: p.Tags, Price: p.Price,
		FreePreview: p.FreePreview, Content: "", Status: p.Status,
		AuthorID: p.AuthorID, AuthorName: a.authorName(p.AuthorID),
		UpdatedAt: p.UpdatedAt.Format(time.RFC3339),
		RatingAvg: ratingAvg(p), RatingCount: p.RatingCount, SalesCount: p.SalesCount,
		Materials: p.Materials,
	}
}

// -------------------------------------------------------------- routes

func (a *App) routePlans(w http.ResponseWriter, r *http.Request, parts []string) {
	sub := seg(parts, 2)
	switch {
	case sub == "" && r.Method == http.MethodGet:
		a.listPlans(w, r)
	case sub == "" && r.Method == http.MethodPost:
		a.createPlan(w, r)
	case sub == "mine" && r.Method == http.MethodGet:
		a.myPlans(w, r)
	case sub != "" && seg(parts, 3) == "publish" && r.Method == http.MethodPost:
		a.publishPlan(w, r, sub)
	case sub != "" && r.Method == http.MethodGet:
		a.planDetail(w, r, sub)
	case sub != "" && r.Method == http.MethodPut:
		a.updatePlan(w, r, sub)
	case sub != "" && r.Method == http.MethodDelete:
		a.deletePlan(w, r, sub)
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

func (a *App) listPlans(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kw := strings.ToLower(strings.TrimSpace(q.Get("q")))
	subject := strings.ToLower(strings.TrimSpace(q.Get("subject")))
	level := strings.ToLower(strings.TrimSpace(q.Get("level")))
	year := strings.ToLower(strings.TrimSpace(q.Get("year")))
	minP, _ := strconv.Atoi(q.Get("min_price"))
	maxP, _ := strconv.Atoi(q.Get("max_price"))
	minRating, _ := strconv.ParseFloat(q.Get("min_rating"), 64)
	sortBy := q.Get("sort")
	if sortBy == "" {
		sortBy = "newest"
	}
	var items []*store.Plan
	for _, p := range a.db.ListPlans() {
		if p.Status != "published" {
			continue
		}
		if subject != "" && !strings.EqualFold(p.Subject, subject) {
			continue
		}
		if level != "" && !strings.EqualFold(p.Level, level) {
			continue
		}
		if year != "" && !strings.EqualFold(p.Year, year) {
			continue
		}
		if minP > 0 && p.Price < minP {
			continue
		}
		if maxP > 0 && p.Price > maxP {
			continue
		}
		if minRating > 0 && ratingAvg(p) < minRating {
			continue
		}
		if kw != "" {
			hay := strings.ToLower(p.Title + " " + p.Topic + " " + p.Objective + " " + strings.Join(p.Tags, " ") + " " + a.authorName(p.AuthorID))
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		items = append(items, p)
	}
	switch sortBy {
	case "price_asc":
		sort.SliceStable(items, func(i, j int) bool { return items[i].Price < items[j].Price })
	case "price_desc":
		sort.SliceStable(items, func(i, j int) bool { return items[i].Price > items[j].Price })
	case "rating":
		sort.SliceStable(items, func(i, j int) bool { return ratingAvg(items[i]) > ratingAvg(items[j]) })
	case "bestselling":
		sort.SliceStable(items, func(i, j int) bool { return items[i].SalesCount > items[j].SalesCount })
	default: // newest, already sorted by UpdatedAt desc from ListPlans
	}
	page := atoiDef(q.Get("page"), 1)
	per := atoiDef(q.Get("page_size"), 9)
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 50 {
		per = 9
	}
	total := len(items)
	start := (page - 1) * per
	views := []*planView{}
	if start < total {
		end := start + per
		if end > total {
			end = total
		}
		viewer := a.viewer(r)
		for _, p := range items[start:end] {
			views = append(views, a.planView(p, false))
		}
		_ = viewer
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items": views, "total": total, "page": page, "page_size": per,
	})
}

// viewer returns the currently logged-in user without failing the request.
func (a *App) viewer(r *http.Request) *store.User {
	c := a.claims(r)
	if c == nil || c.Purpose != "" {
		return nil
	}
	return a.db.GetUser(c.Sub)
}

func (a *App) planDetail(w http.ResponseWriter, r *http.Request, id string) {
	p := a.db.GetPlan(id)
	if p == nil {
		writeErr(w, http.StatusNotFound, "Fiche introuvable.")
		return
	}
	viewer := a.viewer(r)
	owner := viewer != nil && (viewer.ID == p.AuthorID || a.isAdmin(viewer))
	if p.Status != "published" && !owner {
		writeErr(w, http.StatusNotFound, "Fiche introuvable.")
		return
	}
	full := a.canSeeFull(viewer, p)
	v := a.planView(p, full)
	v.Unlocked = full
	v.Content = ""
	if full {
		v.Content = p.Content
	}
	similar := []*planView{}
	for _, s := range a.db.ListPlans() {
		if len(similar) >= 4 {
			break
		}
		if s.ID == p.ID || s.Status != "published" {
			continue
		}
		if s.Subject == p.Subject || s.Level == p.Level {
			similar = append(similar, a.planView(s, false))
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"plan": v, "similar": similar})
}

func (a *App) myPlans(w http.ResponseWriter, r *http.Request) {
	u := a.authRole(w, r, "master_teacher")
	if u == nil {
		return
	}
	views := []*planView{}
	for _, p := range a.db.ListPlans() {
		if p.AuthorID == u.ID {
			v := a.planView(p, true)
			v.Content = p.Content
			v.Unlocked = true
			views = append(views, v)
		}
	}
	writeJSON(w, http.StatusOK, views)
}

type planInput struct {
	Title       string           `json:"title"`
	Subject     string           `json:"subject"`
	Level       string           `json:"level"`
	Year        string           `json:"year"`
	Topic       string           `json:"topic"`
	Objective   string           `json:"objective"`
	Tags        []string         `json:"tags"`
	Price       int              `json:"price"`
	FreePreview string           `json:"free_preview"`
	Content     string           `json:"content"`
	Materials   []store.Material `json:"materials"`
	Quiz        *store.Quiz      `json:"quiz"`
	Status      string           `json:"status"`
}

func validYears(level string) []string {
	switch level {
	case "primaire":
		return []string{"1", "2", "3", "4", "5"}
	case "moyen":
		return []string{"1", "2", "3", "4"}
	case "secondaire":
		return []string{"1", "2", "3"}
	}
	return nil
}

func (a *App) validatePlan(w http.ResponseWriter, in *planInput) bool {
	in.Title = strings.TrimSpace(in.Title)
	in.Subject = strings.TrimSpace(in.Subject)
	in.Year = strings.TrimSpace(in.Year)
	if len(in.Title) < 3 || len(in.Title) > 140 {
		writeErr(w, http.StatusBadRequest, "Le titre doit faire entre 3 et 140 caracteres.")
		return false
	}
	if len(in.Subject) < 2 || len(in.Subject) > 60 {
		writeErr(w, http.StatusBadRequest, "Matiere invalide.")
		return false
	}
	if in.Level != "primaire" && in.Level != "moyen" && in.Level != "secondaire" {
		writeErr(w, http.StatusBadRequest, "Niveau invalide: primaire, moyen ou secondaire.")
		return false
	}
	okYear := false
	for _, y := range validYears(in.Level) {
		if in.Year == y {
			okYear = true
		}
	}
	if !okYear {
		writeErr(w, http.StatusBadRequest, "Annee scolaire invalide pour ce niveau.")
		return false
	}
	if in.Price < 0 || in.Price > 20000 {
		writeErr(w, http.StatusBadRequest, "Prix invalide (0 a 20000 DA).")
		return false
	}
	if len(in.Tags) > 8 {
		writeErr(w, http.StatusBadRequest, "8 etiquettes maximum.")
		return false
	}
	if len(in.Materials) > 20 {
		writeErr(w, http.StatusBadRequest, "20 supports au maximum.")
		return false
	}
	if in.Quiz != nil {
		if len(in.Quiz.Questions) == 0 || len(in.Quiz.Questions) > 20 {
			writeErr(w, http.StatusBadRequest, "Un quiz doit contenir entre 1 et 20 questions.")
			return false
		}
		for i := range in.Quiz.Questions {
			qu := &in.Quiz.Questions[i]
			if len(qu.Choices) < 2 || len(qu.Choices) > 6 || qu.Answer < 0 || qu.Answer >= len(qu.Choices) || strings.TrimSpace(qu.Prompt) == "" {
				writeErr(w, http.StatusBadRequest, "Question de quiz invalide (2 a 6 choix, reponse dans les choix).")
				return false
			}
			if qu.ID == "" {
				qu.ID = security.NewTokenID()
			}
		}
	}
	return true
}

func (a *App) fillPlan(p *store.Plan, in *planInput, now time.Time) {
	p.Title = in.Title
	p.Subject = in.Subject
	p.Level = in.Level
	p.Year = in.Year
	p.Topic = Plain(in.Topic)
	p.Objective = Plain(in.Objective)
	tags := []string{}
	for _, t := range in.Tags {
		t = Plain(t)
		if t != "" && len(t) <= 30 {
			tags = append(tags, t)
		}
	}
	p.Tags = tags
	p.Price = in.Price
	p.FreePreview = Plain(in.FreePreview)
	p.Content = SanitizeHTML(in.Content)
	if len(p.Content) > 200000 {
		p.Content = p.Content[:200000]
	}
	// keep only uploads that exist
	mats := []store.Material{}
	for _, m := range in.Materials {
		// only uploads that exist and belong to the plan author are attached
		if f := a.db.GetFileMeta(m.FileID); f != nil && f.OwnerID == p.AuthorID {
			mats = append(mats, store.Material{FileID: f.ID, Name: f.OrigName, Size: f.Size, Ext: f.Ext})
		}
	}
	p.Materials = mats
	p.Quiz = in.Quiz
	p.UpdatedAt = now
}

func (a *App) createPlan(w http.ResponseWriter, r *http.Request) {
	u := a.authRole(w, r, "master_teacher")
	if u == nil {
		return
	}
	var in planInput
	if !decode(w, r, &in) {
		return
	}
	if !a.validatePlan(w, &in) {
		return
	}
	now := time.Now().UTC()
	p := &store.Plan{ID: security.NewTokenID(), AuthorID: u.ID, Status: "draft", CreatedAt: now}
	a.fillPlan(p, &in, now)
	if in.Status == "published" {
		p.Status = "published"
	}
	a.db.PutPlan(p)
	a.db.Save()
	a.logActivity(u, "publication", "Nouvelle fiche: "+p.Title)
	v := a.planView(p, true)
	v.Content = p.Content
	v.Unlocked = true
	writeJSON(w, http.StatusCreated, v)
}

func (a *App) ownPlan(w http.ResponseWriter, r *http.Request, id string) *store.Plan {
	u := a.authRole(w, r, "master_teacher")
	if u == nil {
		return nil
	}
	p := a.db.GetPlan(id)
	if p == nil {
		writeErr(w, http.StatusNotFound, "Fiche introuvable.")
		return nil
	}
	if p.AuthorID != u.ID && !a.isAdmin(u) {
		writeErr(w, http.StatusForbidden, "Vous ne pouvez modifier que vos propres fiches.")
		return nil
	}
	return p
}

func (a *App) updatePlan(w http.ResponseWriter, r *http.Request, id string) {
	p := a.ownPlan(w, r, id)
	if p == nil {
		return
	}
	var in planInput
	if !decode(w, r, &in) {
		return
	}
	if !a.validatePlan(w, &in) {
		return
	}
	a.fillPlan(p, &in, time.Now().UTC())
	a.db.PutPlan(p)
	a.db.Save()
	a.logActivity(a.mustUser(p.AuthorID), "publication", "Fiche mise a jour: "+p.Title)
	v := a.planView(p, true)
	v.Content = p.Content
	v.Unlocked = true
	writeJSON(w, http.StatusOK, v)
}

func (a *App) mustUser(id string) *store.User { return a.db.GetUser(id) }

func (a *App) publishPlan(w http.ResponseWriter, r *http.Request, id string) {
	p := a.ownPlan(w, r, id)
	if p == nil {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Status != "published" && in.Status != "draft" {
		writeErr(w, http.StatusBadRequest, "Etat invalide.")
		return
	}
	p.Status = in.Status
	p.UpdatedAt = time.Now().UTC()
	a.db.PutPlan(p)
	a.db.Save()
	writeJSON(w, http.StatusOK, a.planView(p, false))
}

func (a *App) deletePlan(w http.ResponseWriter, r *http.Request, id string) {
	p := a.ownPlan(w, r, id)
	if p == nil {
		return
	}
	a.db.DeletePlan(id)
	a.db.Save()
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

package server

import (
	"net/http"
	"strings"
	"time"

	"plateforme/internal/security"
	"plateforme/internal/store"
)

// recomputeRating recalcule la moyenne de la fiche depuis ses avis.
// La moyenne est toujours calculee cote serveur, jamais fournie par le client.
func (a *App) recomputeRating(p *store.Plan) {
	sum, count := 0, 0
	for _, rv := range a.db.ListReviews() {
		if rv.PlanID == p.ID {
			sum += rv.Rating
			count++
		}
	}
	p.RatingSum = sum
	p.RatingCount = count
	a.db.PutPlan(p)
}

// GET  /api/ratings/{planID}  liste des avis
// POST /api/ratings/{planID}  creer ou modifier l'avis de l'appelant (acheteurs seulement)
func (a *App) routeRatings(w http.ResponseWriter, r *http.Request, parts []string) {
	planID := seg(parts, 2)
	p := a.db.GetPlan(planID)
	if p == nil || (p.Status != "published" && !a.isAdmin(a.viewer(r))) {
		writeErr(w, http.StatusNotFound, "Fiche introuvable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		out := []map[string]interface{}{}
		for _, rv := range a.db.ListReviews() {
			if rv.PlanID != p.ID {
				continue
			}
			out = append(out, map[string]interface{}{
				"id": rv.ID, "name": a.authorName(rv.UserID),
				"rating": rv.Rating, "comment": rv.Comment,
				"created_at": rv.CreatedAt.Format(time.RFC3339),
			})
		}
		writeJSON(w, http.StatusOK, out)
	case http.MethodPost:
		u := a.auth(w, r)
		if u == nil {
			return
		}
		if !a.isPaidBuyer(u.ID, p.ID) {
			writeErr(w, http.StatusForbidden, "Seul un acheteur peut noter cette fiche.")
			return
		}
		var in struct {
			Rating  int    `json:"rating"`
			Comment string `json:"comment"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Rating < 1 || in.Rating > 5 {
			writeErr(w, http.StatusBadRequest, "La note doit etre comprise entre 1 et 5.")
			return
		}
		comment := strings.TrimSpace(Plain(in.Comment))
		if len(comment) > 600 {
			comment = comment[:600]
		}
		var existing *store.Review
		for _, rv := range a.db.ListReviews() {
			if rv.PlanID == p.ID && rv.UserID == u.ID {
				existing = rv
				break
			}
		}
		if existing == nil {
			existing = &store.Review{
				ID: security.NewTokenID(), PlanID: p.ID, UserID: u.ID,
				CreatedAt: time.Now().UTC(),
			}
		}
		existing.Rating = in.Rating
		existing.Comment = comment
		a.db.PutReview(existing)
		a.recomputeRating(p)
		a.db.Save()
		a.logActivity(u, "avis", "Note "+itoa(in.Rating)+"/5 sur la fiche: "+p.Title)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"id": existing.ID, "rating": existing.Rating, "comment": existing.Comment,
		})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Methode non autorisee.")
	}
}

// GET  /api/comments/{planID}  fil de discussion de la fiche
// POST /api/comments/{planID}  poster un message (acheteur, auteur ou admin)
func (a *App) routeComments(w http.ResponseWriter, r *http.Request, parts []string) {
	planID := seg(parts, 2)
	p := a.db.GetPlan(planID)
	if p == nil {
		writeErr(w, http.StatusNotFound, "Fiche introuvable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		// a draft thread is private to its author and the administration
		if p.Status != "published" {
			u := a.viewer(r)
			if u == nil || (u.ID != p.AuthorID && !a.isAdmin(u)) {
				writeErr(w, http.StatusNotFound, "Fiche introuvable.")
				return
			}
		}
		out := []map[string]interface{}{}
		for _, c := range a.db.ListComments() {
			if c.PlanID != p.ID {
				continue
			}
			out = append(out, map[string]interface{}{
				"id": c.ID, "name": a.authorName(c.UserID), "body": c.Body,
				"created_at": c.CreatedAt.Format(time.RFC3339),
			})
		}
		writeJSON(w, http.StatusOK, out)
	case http.MethodPost:
		u := a.auth(w, r)
		if u == nil {
			return
		}
		if u.ID != p.AuthorID && !a.isAdmin(u) && !a.isPaidBuyer(u.ID, p.ID) {
			writeErr(w, http.StatusForbidden, "Discussion reservee aux acheteurs de la fiche.")
			return
		}
		var in struct {
			Body string `json:"body"`
		}
		if !decode(w, r, &in) {
			return
		}
		body := strings.TrimSpace(Plain(in.Body))
		if body == "" || len(body) > 800 {
			writeErr(w, http.StatusBadRequest, "Message invalide (1 a 800 caracteres).")
			return
		}
		c := &store.Comment{
			ID: security.NewTokenID(), PlanID: p.ID, UserID: u.ID,
			Body: body, CreatedAt: time.Now().UTC(),
		}
		a.db.PutComment(c)
		a.db.Save()
		a.logActivity(u, "discussion", "Nouveau message sur: "+p.Title)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"id": c.ID, "name": u.Name, "body": c.Body,
			"created_at": c.CreatedAt.Format(time.RFC3339),
		})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "Methode non autorisee.")
	}
}

// GET  /api/quiz/{planID}              questions (sans les reponses)
// POST /api/quiz/{planID}/attempt      rendre une copie {answers:[...]}
// GET  /api/quiz/{planID}/attempts     mes tentatives precedentes
func (a *App) routeQuiz(w http.ResponseWriter, r *http.Request, parts []string) {
	planID := seg(parts, 2)
	p := a.db.GetPlan(planID)
	if p == nil {
		writeErr(w, http.StatusNotFound, "Fiche introuvable.")
		return
	}
	u := a.auth(w, r)
	if u == nil {
		return
	}
	if p.Quiz == nil || len(p.Quiz.Questions) == 0 {
		writeErr(w, http.StatusNotFound, "Aucun quiz n'est attache a cette fiche.")
		return
	}
	if !a.canSeeFull(u, p) {
		writeErr(w, http.StatusForbidden, "Quiz reserve a l'auteur et aux acheteurs.")
		return
	}
	sub := seg(parts, 3)
	switch {
	case sub == "" && r.Method == http.MethodGet:
		qs := []map[string]interface{}{}
		for _, q := range p.Quiz.Questions {
			qs = append(qs, map[string]interface{}{
				"id": q.ID, "prompt": q.Prompt, "choices": q.Choices,
			})
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"title": p.Quiz.Title, "questions": qs,
		})
	case sub == "attempt" && r.Method == http.MethodPost:
		var in struct {
			Answers []int `json:"answers"`
		}
		if !decode(w, r, &in) {
			return
		}
		if len(in.Answers) != len(p.Quiz.Questions) {
			writeErr(w, http.StatusBadRequest, "Une reponse est attendue pour chaque question.")
			return
		}
		correct := []bool{}
		score := 0
		for i, q := range p.Quiz.Questions {
			ok := in.Answers[i] >= 0 && in.Answers[i] < len(q.Choices) && in.Answers[i] == q.Answer
			correct = append(correct, ok)
			if ok {
				score++
			}
		}
		total := len(p.Quiz.Questions)
		at := &store.QuizAttempt{
			ID: security.NewTokenID(), PlanID: p.ID, UserID: u.ID,
			Score: score, Total: total, CreatedAt: time.Now().UTC(),
		}
		a.db.PutQuizAttempt(at)
		a.db.Save()
		a.logActivity(u, "quiz", "Score "+itoa(score)+"/"+itoa(total)+" sur: "+p.Title)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"id": at.ID, "score": score, "total": total, "correct": correct,
		})
	case sub == "attempts" && r.Method == http.MethodGet:
		out := []map[string]interface{}{}
		for _, at := range a.db.ListQuizAttempts() {
			if at.PlanID == p.ID && at.UserID == u.ID {
				out = append(out, map[string]interface{}{
					"id": at.ID, "score": at.Score, "total": at.Total,
					"created_at": at.CreatedAt.Format(time.RFC3339),
				})
			}
		}
		writeJSON(w, http.StatusOK, out)
	default:
		writeErr(w, http.StatusNotFound, "Route inconnue.")
	}
}

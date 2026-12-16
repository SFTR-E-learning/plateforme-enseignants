package server

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"plateforme/internal/store"
)

// Seed installe les comptes et contenus de demonstration la premiere fois
// que la base est vide. Comptes et mots de passe: voir README.md.
func (a *App) Seed() {
	// Demo accounts and fixed passwords are for local demonstrations only:
	// without SEED_DEMO=true a production volume is never seeded.
	if os.Getenv("SEED_DEMO") != "true" {
		return
	}
	if len(a.db.ListUsers()) > 0 {
		return
	}
	log.Printf("base vide: insertion des donnees de demonstration")
	now := time.Now().UTC()

	// Les mots de passe de demonstration ne figurent pas dans ce fichier:
	// seuls leurs hachages PBKDF2 sont stockes ici, avec des sels fixes et
	// uniquement pour les comptes de demonstration (SEED_DEMO=true).
	demoHashes := map[string]string{
		"master_teacher": "pbkdf2-sha256$210000$83b0fd30082cc1507260e35c8703abea$c59347cf5fd74bdf9040ed9f4dc55feb7fb83f6df8dc4e226d38b14664e10486",
		"teacher":        "pbkdf2-sha256$210000$be03c66fa7c392e39258801f927b0a5a$2639d1788577388e7114eead6ccf9b63f9c9d0db9fee1f84f046be41caf713c8",
		"admin":          "pbkdf2-sha256$210000$fc8cf7cb4463ac8faaa1c150c940b592$975268fa956e153993737972f21f78f72c866e914ba910225b3b7783d267822f",
	}
	mkUser := func(id, email, name, role, wilaya, bio string) *store.User {
		h, ok := demoHashes[role]
		if !ok {
			log.Printf("seed: role inconnu %s", role)
			return nil
		}
		u := &store.User{
			ID: id, Email: email, Name: name, Role: role, Wilaya: wilaya,
			Bio: bio, PassHash: h, CreatedAt: now,
		}
		a.db.PutUser(u)
		return u
	}

	amina := mkUser("u-amina", "amina.belkacem@plateforme.dz", "Amina Belkacem", "master_teacher", "Constantine", "Enseignante d'anglais, 14 ans d'experience, specialitee en comprehension ecrite au college et au lycee.")
	sofiane := mkUser("u-sofiane", "sofiane.merabet@plateforme.dz", "Sofiane Merabet", "master_teacher", "Oran", "Formateur en anglais, sequences orales et projets pour le secondaire.")
	nadia := mkUser("u-nadia", "nadia.cherif@plateforme.dz", "Nadia Cherif", "master_teacher", "Alger", "Primaire et moyen: alphabet, phonetique et jeux de langue.")
	karim := mkUser("u-karim", "karim.boumediene@lycee.dz", "Karim Boumediene", "teacher", "Blida", "Enseignant d'anglais au lycee, premiere annee.")
	sara := mkUser("u-sara", "sara.hamidi@college.dz", "Sara Hamidi", "teacher", "Annaba", "Enseignante d'anglais au college, niveaux 1 et 2 moyen.")
	mkUser("u-admin", "admin@plateforme.dz", "Administration", "admin", "Alger", "Compte plateforme pour la demo: confirmation des virements et des versements.")

	if amina == nil || sofiane == nil || nadia == nil {
		return
	}

	// Un vrai petit fichier PDF pour que les.telechargements fonctionnent.
	miniPDF := []byte("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>endobj\ntrailer<</Size 4/Root 1 0 R>>\n%%EOF\n")
	mkMaterial := func(owner *store.User, id, origName string) store.Material {
		stored := id + ".pdf"
		if err := os.WriteFile(filepath.Join(a.uploadsDir, stored), miniPDF, 0o644); err != nil {
			log.Printf("seed material: %v", err)
		}
		a.db.PutFileMeta(&store.FileMeta{
			ID: id, OwnerID: owner.ID, OrigName: origName, Stored: stored,
			Ext: "pdf", Size: int64(len(miniPDF)), CreatedAt: now,
		})
		return store.Material{FileID: id, Name: origName, Size: int64(len(miniPDF)), Ext: "pdf"}
	}
	m1 := mkMaterial(amina, "f-seed-1", "fiche-eleve-comprehension-ecrite.pdf")
	m2 := mkMaterial(amina, "f-seed-2", "grille-correction-expression-ecrite.pdf")
	m3 := mkMaterial(sofiane, "f-seed-3", "supports-projet-orale.pdf")
	m4 := mkMaterial(nadia, "f-seed-4", "alphabet-modedle-ecriture.pdf")

	day := func(n int) time.Time { return now.AddDate(0, 0, -n) }

	type seedPlan struct {
		id, authorID, title, subject, level, year, topic, objective, preview, content string
		tags                                                                          []string
		price                                                                         int
		mats                                                                          []store.Material
		quiz                                                                          *store.Quiz
		created                                                                       int
	}
	plans := []seedPlan{
		{"p1", amina.ID, "Comprehension ecrite: un dialogue au marche", "Anglais", "moyen", "2", "Life in Algeria", "Lire et comprendre un dialogue simple, reperer les informations essentielles.", "Dialogue complet avec deux questions guidees pour decouvrir la sequence.", "<h2>Objectif</h2><p>L'eleve lit un dialogue au marche et releve les mots-cles.</p><h2>Deroulement</h2><ul><li>Mise en situation: vocabulaire du marche.</li><li>Lecture silencieuse du dialogue.</li><li>Reperage: qui, ou, combien.</li><li>Verification orale collective.</li></ul><h2>Evaluation</h2><p>Trois questions de comprehension, une phrase a completer.</p>", []string{"dialogue", "marche", "lecture"}, 500, []store.Material{m1}, nil, 40},
		{"p2", amina.ID, "Expression ecrite: la lettre informelle", "Anglais", "secondaire", "2", "Written expression", "Rediger une lettre informelle de 80 a 100 mots avec un plan clair.", "Modele de lettre et liste de connecteurs.", "<h2>Objectif</h2><p>Produire un ecrit court et organise.</p><h2>Deroulement</h2><ul><li>Analyse du modele: forme et registre.</li><li>Boite a outils: connecteurs.</li><li>Redaction guidee.</li></ul><h2>Evaluation</h2><p>Grille critique, formulation, organisation.</p>", []string{"lettre", "redaction"}, 700, []store.Material{m2}, nil, 35},
		{"p3", amina.ID, "Preparation BAC: comprehension des l'ecrit", "Anglais", "secondaire", "3", "BAC preparation", "Traiter un texte de BAC: stratgie de lecture et gestion du temps.", "Un texte court avec deux questions, la sequence complete est payante.", "<h2>Objectif</h2><p>Se entrainer au format du BAC.</p><h2>Deroulement</h2><ul><li>Lecture global puis detaillee.</li><li>Methodes de reponse.</li><li>Un sujet complet corrige.</li></ul>", []string{"bac", "examen", "terminal"}, 1500, []store.Material{m1, m2}, nil, 30},
		{"p4", sofiane.ID, "Production orale: decrire sa wilaya", "Anglais", "moyen", "3", "My region", "Presenter sa wilaya a l'oral en 2 minutes avec des phrases simples.", "Banque de vocabulaire regional.", "<h2>Objectif</h2><p>Parler de sa region avec assurance.</p><h2>Deroulement</h2><ul><li>Lexique: sites, climat, produits.</li><li>Modelisation par l'enseignant.</li><li>Prise de parole en binome.</li></ul>", []string{"oral", "description"}, 600, []store.Material{m3}, nil, 25},
		{"p5", sofiane.ID, "Projet: un mini-podcast en anglais", "Anglais", "secondaire", "1", "Project work", "Realiser un podcast de groupe de 3 minutes.", "Trame de scenario.", "<h2>Objectif</h2><p>Produire un oral coopratif.</p><h2>Deroulement</h2><ul><li>Formation des groupes.</li><li>Scenario et repetitions.</li><li>Enregistrement.</li></ul>", []string{"projet", "podcast", "coopratif"}, 900, []store.Material{m3}, nil, 20},
		{"p6", nadia.ID, "Alphabet et sons: cycle primaire", "Anglais", "primaire", "3", "Letters and sounds", "Reconnaitre et recopier les 26 lettres, associer chaque lettre a son son.", "Parcours alphabet complet avec coloriages.", "<h2>Objectif</h2><p>Decouvrir l'alphabet anglais.</p><h2>Deroulement</h2><ul><li>Chant de l'alphabet.</li><li>Trac sur l'ardoise.</li><li>Jeu des sons.</li></ul>", []string{"alphabet", "primaire"}, 300, []store.Material{m4}, nil, 50},
		{"p7", nadia.ID, "Phonetique: les voyelles courtes", "Anglais", "primaire", "4", "Vowel sounds", "Distinguer a e i o u courts dans des mots courants.", "Douze paires minimales.", "<h2>Objectif</h2><p>Entendre et reproduire les voyelles courtes.</p><h2>Deroulement</h2><ul><li>Ecoute modele.</li><li>Triangles minimal.</li><li>Dictage ludique.</li></ul>", []string{"phonetique", "voyelles"}, 400, nil, nil, 45},
		{"p8", amina.ID, "Grammaire: le present simple avec quiz", "Anglais", "moyen", "4", "Grammar", "Maitriser le present simple: formes affirmative, negative, interrogative.", "Les trois premieres regles avec exemples.", "<h2>Objectif</h2><p>Utiliser le present simple correctement.</p><h2>Deroulement</h2><ul><li>Regle de la 3e personne.</li><li>Negation avec do/does.</li><li>Questions courtes.</li></ul><h2>Quiz</h2><p>Huit questions de grammaire a la fin de la fiche.</p>", []string{"grammaire", "present", "quiz"}, 800, []store.Material{m2}, &store.Quiz{
			Title: "Quiz: present simple",
			Questions: []store.QuizQuestion{
				{ID: "q1", Prompt: "She ___ to school every day.", Choices: []string{"go", "goes", "going", "gone"}, Answer: 1},
				{ID: "q2", Prompt: "They ___ football on Fridays.", Choices: []string{"plays", "is playing", "play", "played"}, Answer: 2},
				{ID: "q3", Prompt: "___ he live in Algiers?", Choices: []string{"Do", "Does", "Is", "Are"}, Answer: 1},
			},
		}, 18},
		{"p9", sofiane.ID, "Comprehension de l'orale: un reportage", "Anglais", "secondaire", "2", "Listening", "Comprendre un document sonore de 2 minutes.", "Transcript partiel.", "<h2>Objectif</h2><p>Comprendre l'essentiel d'un oral.</p><h2>Deroulement</h2><ul><li>Pre ecoute.</li><li>Prises d'notes.</li><li>Reformulation.</li></ul>", []string{"listening", "audio"}, 650, nil, nil, 12},
		{"p10", nadia.ID, "Vocabulaire: les couleurs et les animaux", "Anglais", "moyen", "1", "Vocabulary", "Acquerir 40 mots de base par le jeu.", "Memory et devinettes.", "<h2>Objectif</h2><p>Enrichir le lexique de base.</p><h2>Deroulement</h2><ul><li>Flashcards.</li><li>Memory game.</li><li>Devinettes orales.</li></ul>", []string{"vocabulaire", "jeux"}, 350, []store.Material{m4}, nil, 8},
		{"d1", amina.ID, "Production ecrite: le paragraphe argumente", "Anglais", "secondaire", "3", "Written expression", "Construire un paragraphe argumente de 120 mots.", "Brouillon en cours.", "<h2>Objectif</h2><p>Argumenter a l'ecrit.</p>", []string{"redaction", "bac"}, 1000, nil, nil, 3},
		{"d2", sofiane.ID, "Debat: la technologie a l'ecole", "Anglais", "secondaire", "1", "Speaking", "Organiser un debat en classe.", "Pistes de reflexion.", "<h2>Objectif</h2><p>Debattre en anglais.</p>", []string{"debat", "oral"}, 750, nil, nil, 1},
	}
	for i := range plans {
		sp := plans[i]
		status := "published"
		if sp.id == "d1" || sp.id == "d2" {
			status = "draft"
		}
		a.db.PutPlan(&store.Plan{
			ID: sp.id, AuthorID: sp.authorID, Title: sp.title, Subject: sp.subject,
			Level: sp.level, Year: sp.year, Topic: sp.topic, Objective: sp.objective,
			Tags: sp.tags, Price: sp.price, FreePreview: sp.preview, Content: sp.content,
			Materials: sp.mats, Quiz: sp.quiz, Status: status,
			CreatedAt: day(sp.created), UpdatedAt: day(sp.created),
		})
	}

	// Quelques ventes payees avec ledger 80/20 et dates etalees.
	buy := func(orderID, buyerID, planID string, days int) *store.Order {
		p := a.db.GetPlan(planID)
		if p == nil {
			return nil
		}
		com, share := split(p.Price)
		o := &store.Order{
			ID: orderID, BuyerID: buyerID, PlanID: planID, Amount: p.Price,
			Commission: com, AuthorShare: share, Method: "chargily",
			Status: "pending_payment", CheckoutID: "sim_seed_" + orderID, CreatedAt: day(days),
		}
		a.db.PutOrder(o)
		a.deliverOrder(o)
		o.CreatedAt = day(days)
		o.PaidAt = day(days)
		a.db.PutOrder(o)
		return o
	}
	buy("o-seed-1", karim.ID, "p1", 22)
	buy("o-seed-2", karim.ID, "p8", 15)
	buy("o-seed-3", sara.ID, "p4", 12)
	buy("o-seed-4", sara.ID, "p6", 9)
	buy("o-seed-5", karim.ID, "p3", 5)
	// Ventes supplementaires chez Amina pour que son solde depasse le seuil
	// de versement de 1 500 DA des la demo.
	buy("o-seed-7", sara.ID, "p2", 4)
	buy("o-seed-8", sara.ID, "p1", 3)
	buy("o-seed-9", sofiane.ID, "p3", 2)

	// Avis des acheteurs + moyenne recalculee cote serveur.
	mkReview := func(id, planID, userID string, rating int, comment string, days int) {
		a.db.PutReview(&store.Review{
			ID: id, PlanID: planID, UserID: userID, Rating: rating,
			Comment: comment, CreatedAt: day(days),
		})
		if p := a.db.GetPlan(planID); p != nil {
			a.recomputeRating(p)
		}
	}
	mkReview("r-seed-1", "p1", karim.ID, 5, "Dialogue tres adaptable a mes classes de 2AM, mes eleves ont adore.", 14)
	mkReview("r-seed-2", "p4", sara.ID, 4, "Bonne trame pour l'oral, j'aurais ajoute plus de vocabulaire regional.", 10)
	mkReview("r-seed-3", "p8", karim.ID, 5, "Le quiz est parfait pour la revision du present simple.", 7)
	mkReview("r-seed-4", "p3", karim.ID, 4, "Utile pour la preparation du BAC, manque un deuxieme sujet.", 3)
	mkReview("r-seed-5", "p6", sara.ID, 5, "Rythme ideal pour mes jeunes eleves de primaire.", 6)

	// Une commande en attente de confirmation par virement pour la demo admin.
	if p := a.db.GetPlan("p9"); p != nil && sara != nil {
		com, share := split(p.Price)
		a.db.PutOrder(&store.Order{
			ID: "o-seed-6", BuyerID: sara.ID, PlanID: "p9", Amount: p.Price,
			Commission: com, AuthorShare: share, Method: "virement",
			Status: "pending_transfer", ConfirmCode: "483920", CreatedAt: day(1),
		})
	}

	// Un versement deja demande chez Amina (solde demo).
	if amina != nil {
		a.db.PutPayout(&store.Payout{
			ID: "pay-seed-1", MasterID: amina.ID, Amount: 1500, Status: "requested",
			BankInfo: "Compte CCP: 00000000 (demo)", CreatedAt: day(2),
		})
	}

	// Discussion exemple.
	a.db.PutComment(&store.Comment{
		ID: "c-seed-1", PlanID: "p1", UserID: karim.ID,
		Body: "Merci pour la sequence, les questions guidees sont claires.", CreatedAt: day(13),
	})
	a.db.PutComment(&store.Comment{
		ID: "c-seed-2", PlanID: "p1", UserID: amina.ID,
		Body: "Avec plaisir, je prepare une variante pour le 4AM.", CreatedAt: day(12),
	})

	a.logActivity(amina, "compte", "Compte maitre forme et publie.")
	a.logActivity(karim, "compte", "Bienvenue sur la plateforme.")

	if err := a.db.Save(); err != nil {
		log.Printf("seed save: %v", err)
	}
}

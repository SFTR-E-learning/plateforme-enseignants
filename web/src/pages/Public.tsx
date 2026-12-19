import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, downloadFile, fmtDA, fmtDate, type OrderView, type PlanListResponse, type PlanView } from "../api";
import { useAuth } from "../auth";

const LEVELS = [
  { v: "", l: "Tous les niveaux" },
  { v: "primaire", l: "Primaire" },
  { v: "moyen", l: "Moyen" },
  { v: "secondaire", l: "Secondaire" },
];
const SUBJECTS = [
  { v: "", l: "Toutes les matieres" },
  { v: "comprehension_ecrite", l: "Comprehension ecrite" },
  { v: "comprehension_orale", l: "Comprehension orale" },
  { v: "production_orale", l: "Production orale" },
  { v: "production_ecrite", l: "Production ecrite" },
  { v: "grammaire", l: "Grammaire" },
  { v: "vocabulaire", l: "Vocabulaire" },
];
const SORTS = [
  { v: "newest", l: "Plus recentes" },
  { v: "price_asc", l: "Prix croissant" },
  { v: "price_desc", l: "Prix decroissant" },
  { v: "rating", l: "Mieux notees" },
  { v: "best_selling", l: "Meilleures ventes" },
];

export function Marketplace() {
  const [q, setQ] = useState("");
  const [subject, setSubject] = useState("");
  const [level, setLevel] = useState("");
  const [minPrice, setMinPrice] = useState("");
  const [maxPrice, setMaxPrice] = useState("");
  const [minRating, setMinRating] = useState("");
  const [sort, setSort] = useState("newest");
  const [page, setPage] = useState(1);
  const [data, setData] = useState<PlanListResponse | null>(null);
  const [err, setErr] = useState("");

  const query = useMemo(() => {
    const p = new URLSearchParams();
    if (q.trim()) p.set("q", q.trim());
    if (subject) p.set("subject", subject);
    if (level) p.set("level", level);
    if (minPrice) p.set("min_price", minPrice);
    if (maxPrice) p.set("max_price", maxPrice);
    if (minRating) p.set("min_rating", minRating);
    if (sort) p.set("sort", sort);
    p.set("page", String(page));
    p.set("page_size", "9");
    return p.toString();
  }, [q, subject, level, minPrice, maxPrice, minRating, sort, page]);

  useEffect(() => {
    setErr("");
    api
      .get<PlanListResponse>("/api/plans?" + query)
      .then(setData)
      .catch((e) => setErr(e.message));
  }, [query]);

  const pages = data ? Math.max(1, Math.ceil(data.total / data.page_size)) : 1;

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Sequences et fiches d'anglais, pretes a enseigner</h1>
          <p className="lede">
            Un catalogue de sequences, de comprehensions et de supports verifies, proposes par des maitres
            d'anglais en exercice. Achat a l'unite, telechargement immediat apres paiement.
          </p>
        </div>
      </div>

      <form className="filters" onSubmit={(e) => e.preventDefault()} aria-label="Filtres du catalogue">
        <label>
          <span>Recherche</span>
          <input
            type="search"
            placeholder="comprehension, present perfect, 2AS..."
            value={q}
            onChange={(e) => {
              setPage(1);
              setQ(e.target.value);
            }}
          />
        </label>
        <label>
          <span>Matiere</span>
          <select
            value={subject}
            onChange={(e) => {
              setPage(1);
              setSubject(e.target.value);
            }}
          >
            {SUBJECTS.map((s) => (
              <option key={s.v} value={s.v}>
                {s.l}
              </option>
            ))}
          </select>
        </label>
        <label>
          <span>Niveau</span>
          <select
            value={level}
            onChange={(e) => {
              setPage(1);
              setLevel(e.target.value);
            }}
          >
            {LEVELS.map((s) => (
              <option key={s.v} value={s.v}>
                {s.l}
              </option>
            ))}
          </select>
        </label>
        <label>
          <span>Prix min (DA)</span>
          <input
            type="number"
            min={0}
            step={50}
            value={minPrice}
            onChange={(e) => {
              setPage(1);
              setMinPrice(e.target.value);
            }}
          />
        </label>
        <label>
          <span>Prix max (DA)</span>
          <input
            type="number"
            min={0}
            step={50}
            value={maxPrice}
            onChange={(e) => {
              setPage(1);
              setMaxPrice(e.target.value);
            }}
          />
        </label>
        <label>
          <span>Note minimum</span>
          <select
            value={minRating}
            onChange={(e) => {
              setPage(1);
              setMinRating(e.target.value);
            }}
          >
            <option value="">Toutes</option>
            <option value="3">3 et plus</option>
            <option value="4">4 et plus</option>
            <option value="4.5">4,5 et plus</option>
          </select>
        </label>
        <label>
          <span>Tri</span>
          <select value={sort} onChange={(e) => setSort(e.target.value)}>
            {SORTS.map((s) => (
              <option key={s.v} value={s.v}>
                {s.l}
              </option>
            ))}
          </select>
        </label>
      </form>

      {err && <p className="alert">{err}</p>}
      {!data && !err && <p className="muted">Chargement du catalogue...</p>}
      {data && data.items.length === 0 && (
        <div className="empty">
          <p>Aucune fiche ne correspond a ces criteres.</p>
          <p className="muted">Elargissez le niveau ou la matiere, ou videz la recherche.</p>
        </div>
      )}

      {data && data.items.length > 0 && (
        <>
          <p className="result-line">
            {data.total} fiche{data.total > 1 ? "s" : ""} trouvee{data.total > 1 ? "s" : ""}, page {data.page} sur {pages}
          </p>
          <ul className="cards">
            {data.items.map((p) => (
              <li key={p.id} className="card">
                <Link to={"/fiche/" + p.id} className="card-link">
                  <div className="card-top">
                    <span className="chip">{labelLevel(p.level)}</span>
                    {p.year && <span className="chip chip-quiet">{p.year}</span>}
                  </div>
                  <h2>{p.title}</h2>
                  <p className="card-meta">
                    {labelSubject(p.subject)} par {p.author_name || "un maitre"}
                  </p>
                  <p className="card-preview">{p.free_preview}</p>
                  <div className="card-foot">
                    <span className="price">{fmtDA(p.price)}</span>
                    <span className="stars">
                      {p.rating_count > 0 ? "★ " + p.rating_avg.toFixed(1) + " (" + p.rating_count + ")" : "Pas encore note"}
                    </span>
                  </div>
                  <p className="card-sales">
                    {p.sales_count} vente{p.sales_count > 1 ? "s" : ""}
                    {p.has_quiz ? ", quiz inclus" : ""}
                  </p>
                </Link>
              </li>
            ))}
          </ul>
          {pages > 1 && (
            <nav className="pager" aria-label="Pagination">
              <button className="btn btn-ghost" disabled={page <= 1} onClick={() => setPage(page - 1)}>
                Precedent
              </button>
              <span>
                {page} / {pages}
              </span>
              <button className="btn btn-ghost" disabled={page >= pages} onClick={() => setPage(page + 1)}>
                Suivant
              </button>
            </nav>
          )}
        </>
      )}
    </section>
  );
}

function labelLevel(v: string) {
  const m: Record<string, string> = {
    primaire: "Primaire",
    moyen: "Moyen",
    secondaire: "Secondaire",
  };
  return m[v] || v;
}
function labelSubject(v: string) {
  const f = SUBJECTS.find((s) => s.v === v);
  return f && f.v ? f.l : v;
}

export function PlanDetailPage() {
  const { id } = useParams();
  const { user } = useAuth();
  const nav = useNavigate();
  const [plan, setPlan] = useState<PlanView | null>(null);
  const [similar, setSimilar] = useState<PlanView[]>([]);
  const [reviews, setReviews] = useState<any[]>([]);
  const [comments, setComments] = useState<any[]>([]);
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const [method, setMethod] = useState("chargily");
  const [created, setCreated] = useState<any>(null);
  const [rating, setRating] = useState(5);
  const [ratedComment, setRatedComment] = useState("");
  const [comment, setComment] = useState("");
  const [quiz, setQuiz] = useState<any>(null);
  const [answers, setAnswers] = useState<number[]>([]);
  const [score, setScore] = useState<any>(null);

  useEffect(() => {
    if (!id) return;
    setErr("");
    api
      .get<{ plan: PlanView; similar: PlanView[] }>("/api/plans/" + id)
      .then((r) => {
        setPlan(r.plan);
        setSimilar(r.similar || []);
      })
      .catch((e) => setErr(e.message));
    api.get<any[]>("/api/ratings/" + id).then(setReviews).catch(() => setReviews([]));
    api.get<any[]>("/api/comments/" + id).then(setComments).catch(() => setComments([]));
  }, [id]);

  async function buy() {
    if (!user) {
      nav("/connexion");
      return;
    }
    setBusy(true);
    setErr("");
    setMsg("");
    try {
      const r = await api.post<any>("/api/orders", { plan_id: id, method });
      setCreated(r);
      if (r.pay_url) {
        window.location.href = r.pay_url;
        return;
      }
      if (r.simulated) setMsg("Paiement simule pret: confirmez ci-dessous pour la demonstration.");
      else setMsg("Commande enregistree.");
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  }

  async function simulate() {
    if (!created) return;
    setBusy(true);
    setErr("");
    try {
      await api.post<any>("/api/orders/simulate-pay/" + created.order.id, {});
      setMsg("Paiement confirme, la fiche est debloquee.");
      const r = await api.get<{ plan: PlanView; similar: PlanView[] }>("/api/plans/" + id);
      setPlan(r.plan);
      setCreated(null);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  }

  async function sendRating(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      await api.post("/api/ratings/" + id, { rating, comment: ratedComment });
      setReviews(await api.get<any[]>("/api/ratings/" + id));
      setRatedComment("");
      setMsg("Merci, votre note est enregistree.");
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function sendComment(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      await api.post("/api/comments/" + id, { body: comment });
      setComment("");
      setComments(await api.get<any[]>("/api/comments/" + id));
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function loadQuiz() {
    setErr("");
    try {
      const q = await api.get<any>("/api/quiz/" + id);
      setQuiz(q);
      setAnswers(new Array(q.questions.length).fill(-1));
      setScore(null);
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function submitQuiz() {
    setErr("");
    try {
      const r = await api.post<any>("/api/quiz/" + id + "/attempt", { answers });
      setScore(r);
    } catch (e: any) {
      setErr(e.message);
    }
  }

  if (err && !plan) return <p className="alert">{err}</p>;
  if (!plan) return <p className="muted">Chargement de la fiche...</p>;

  return (
    <article className="detail">
      <header className="detail-head">
        <p className="crumbs">
          <Link to="/">Catalogue</Link> / {labelLevel(plan.level)} / {labelSubject(plan.subject)}
        </p>
        <h1>{plan.title}</h1>
        <p className="lede">{plan.objective}</p>
        <ul className="chips">
          <li className="chip">{labelLevel(plan.level)}</li>
          {plan.year && <li className="chip">{plan.year}</li>}
          <li className="chip">{labelSubject(plan.subject)}</li>
          {plan.tags.map((t) => (
            <li key={t} className="chip chip-quiet">
              {t}
            </li>
          ))}
        </ul>
        <p className="muted">
          Proposition de {plan.author_name || "un maitre"}, mise a jour le {fmtDate(plan.updated_at)}.
          {plan.rating_count > 0
            ? " Note moyenne " + plan.rating_avg.toFixed(1) + "/5 sur " + plan.rating_count + " avis."
            : " Aucun avis pour le moment."}
        </p>
      </header>

      {err && <p className="alert">{err}</p>}
      {msg && <p className="ok">{msg}</p>}

      <div className="detail-grid">
        <div className="detail-main">
          <section className="block">
            <h2>Apercu gratuit</h2>
            <p className="preview">{plan.free_preview || "Aucun apercu fourni."}</p>
          </section>

          <section className="block">
            <h2>Contenu de la sequence</h2>
            {plan.unlocked && plan.content ? (
              <div className="prose" dangerouslySetInnerHTML={{ __html: plan.content }} />
            ) : (
              <p className="locked">
                Le contenu complet et les supports se debloquent apres l'achat. Prix: {fmtDA(plan.price)}.
              </p>
            )}
          </section>

          <section className="block">
            <h2>Supports joints</h2>
            {plan.materials.length === 0 ? (
              <p className="muted">Aucun support joint.</p>
            ) : (
              <ul className="materials">
                {plan.materials.map((m) => (
                  <li key={m.file_id}>
                    <span className="mat-name">{m.name}</span>
                    <span className="muted">
                      {m.ext.toUpperCase()}, {Math.max(1, Math.round(m.size / 1024))} Ko
                    </span>
                    {plan.unlocked ? (
                      <button
                        className="btn btn-ghost btn-sm"
                        onClick={() => downloadFile(m.file_id, m.name).catch((e) => setErr(e.message))}
                      >
                        Telecharger
                      </button>
                    ) : (
                      <span className="muted">reserve aux acheteurs</span>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </section>

          {plan.has_quiz && (
            <section className="block">
              <h2>Quiz de verification</h2>
              {!plan.unlocked ? (
                <p className="muted">Le quiz est reserve a l'auteur et aux acheteurs.</p>
              ) : !quiz ? (
                <button className="btn btn-ghost" onClick={loadQuiz}>
                  Ouvrir le quiz
                </button>
              ) : (
                <div>
                  <p className="quiz-title">{quiz.title}</p>
                  {quiz.questions.map((qq: any, i: number) => (
                    <fieldset key={qq.id} className="quiz-q">
                      <legend>
                        {i + 1}. {qq.prompt}
                      </legend>
                      {qq.choices.map((c: string, ci: number) => (
                        <label key={ci} className="quiz-choice">
                          <input
                            type="radio"
                            name={"q" + i}
                            checked={answers[i] === ci}
                            onChange={() => {
                              const a = answers.slice();
                              a[i] = ci;
                              setAnswers(a);
                            }}
                          />
                          <span>{c}</span>
                        </label>
                      ))}
                    </fieldset>
                  ))}
                  <button className="btn btn-primary" onClick={submitQuiz} disabled={answers.some((a) => a < 0)}>
                    Valider mes reponses
                  </button>
                  {score && (
                    <p className="ok">
                      Score: {score.score} / {score.total}
                    </p>
                  )}
                </div>
              )}
            </section>
          )}

          <section className="block">
            <h2>Avis des acheteurs</h2>
            {reviews.length === 0 ? (
              <p className="muted">Aucun avis pour le moment.</p>
            ) : (
              <ul className="reviews">
                {reviews.map((r) => (
                  <li key={r.id}>
                    <div className="review-head">
                      <strong>{r.name}</strong>
                      <span className="stars">{"★".repeat(r.rating)}{"☆".repeat(5 - r.rating)}</span>
                      <span className="muted">{fmtDate(r.created_at)}</span>
                    </div>
                    {r.comment && <p>{r.comment}</p>}
                  </li>
                ))}
              </ul>
            )}
            {user && plan.unlocked && (
              <form className="inline-form" onSubmit={sendRating}>
                <label>
                  <span>Votre note</span>
                  <select value={rating} onChange={(e) => setRating(Number(e.target.value))}>
                    {[5, 4, 3, 2, 1].map((n) => (
                      <option key={n} value={n}>
                        {n} / 5
                      </option>
                    ))}
                  </select>
                </label>
                <label className="grow">
                  <span>Commentaire (facultatif)</span>
                  <input value={ratedComment} onChange={(e) => setRatedComment(e.target.value)} maxLength={600} />
                </label>
                <button className="btn btn-primary">Publier la note</button>
              </form>
            )}
            {!user && <p className="muted">Connectez-vous pour noter cette fiche.</p>}
          </section>

          <section className="block">
            <h2>Discussion</h2>
            {comments.length === 0 ? (
              <p className="muted">Aucun message pour le moment.</p>
            ) : (
              <ul className="thread">
                {comments.map((c) => (
                  <li key={c.id}>
                    <div className="review-head">
                      <strong>{c.name}</strong>
                      <span className="muted">{fmtDate(c.created_at)}</span>
                    </div>
                    <p>{c.body}</p>
                  </li>
                ))}
              </ul>
            )}
            {user && plan.unlocked && (
              <form className="inline-form" onSubmit={sendComment}>
                <label className="grow">
                  <span>Votre message</span>
                  <input value={comment} onChange={(e) => setComment(e.target.value)} maxLength={800} />
                </label>
                <button className="btn btn-primary">Envoyer</button>
              </form>
            )}
          </section>
        </div>

        <aside className="detail-side">
          <div className="buybox">
            <p className="price-lg">{fmtDA(plan.price)}</p>
            <p className="muted">
              {plan.materials.length} support{plan.materials.length > 1 ? "s" : ""}, acces immediat apres paiement.
            </p>
            {plan.unlocked ? (
              <p className="ok">Cette fiche est dans votre bibliotheque.</p>
            ) : user && user.id === plan.author_id ? (
              <p className="muted">Vous etes l'auteur de cette fiche.</p>
            ) : !created ? (
              <>
                <fieldset className="pay-methods">
                  <legend>Moyen de paiement</legend>
                  <label className="quiz-choice">
                    <input type="radio" checked={method === "chargily"} onChange={() => setMethod("chargily")} />
                    <span>Carte Edahabia ou CIB (Chargily)</span>
                  </label>
                  <label className="quiz-choice">
                    <input type="radio" checked={method === "virement"} onChange={() => setMethod("virement")} />
                    <span>Virement bancaire avec code de confirmation</span>
                  </label>
                </fieldset>
                <button className="btn btn-primary btn-block" onClick={buy} disabled={busy}>
                  {busy ? "Traitement..." : "Acheter cette fiche"}
                </button>
                <p className="fine">
                  Commission de la plateforme: 20 pour cent. Le maitre recoit 80 pour cent du montant.
                </p>
              </>
            ) : (
              <div className="checkout">
                <p className="muted">Commande {created.order.id.slice(0, 8)} enregistree.</p>
                {created.order.confirm_code && (
                  <p>
                    Code de confirmation: <strong>{created.order.confirm_code}</strong>
                  </p>
                )}
                {created.instruction && <p className="fine">{created.instruction}</p>}
                {created.notice && <p className="fine">{created.notice}</p>}
                {created.simulated && (
                  <button className="btn btn-primary btn-block" onClick={simulate} disabled={busy}>
                    Simuler le paiement
                  </button>
                )}
              </div>
            )}
          </div>
          <div className="side-facts">
            <p>
              <strong>{plan.sales_count}</strong> ventes
            </p>
            <p>
              <strong>{plan.rating_count}</strong> avis
            </p>
            <p>
              <strong>{plan.materials.length}</strong> supports
            </p>
          </div>
        </aside>
      </div>

      {similar.length > 0 && (
        <section className="block">
          <h2>Fiches similaires</h2>
          <ul className="cards cards-compact">
            {similar.map((s) => (
              <li key={s.id} className="card">
                <Link to={"/fiche/" + s.id} className="card-link">
                  <h3>{s.title}</h3>
                  <p className="card-meta">
                    {labelLevel(s.level)}, {fmtDA(s.price)}
                  </p>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
    </article>
  );
}

export type { OrderView };

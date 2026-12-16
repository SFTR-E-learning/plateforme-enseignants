import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { api, fmtDA, fmtDate, type PlanView } from "../api";

interface Stats {
  published_plans: number;
  sales_count: number;
  revenue_da: number;
  earned_da: number;
  requested_da: number;
  paid_out_da: number;
  available_da: number;
  top_plans: { plan_id: string; title: string; sales: number; earnings: number }[];
  min_payout_da: number;
  commission_pct: number;
}

export function Studio() {
  const [stats, setStats] = useState<Stats | null>(null);
  const [mine, setMine] = useState<PlanView[]>([]);
  const [sales, setSales] = useState<any[]>([]);
  const [ledger, setLedger] = useState<any[]>([]);
  const [payouts, setPayouts] = useState<any[]>([]);
  const [analytics, setAnalytics] = useState<any>(null);
  const [amount, setAmount] = useState("");
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");

  function load() {
    api.get<Stats>("/api/master/stats").then(setStats).catch((e) => setErr(e.message));
    api.get<PlanView[]>("/api/plans/mine").then(setMine).catch(() => setMine([]));
    api.get<any[]>("/api/orders/sales").then(setSales).catch(() => setSales([]));
    api.get<any[]>("/api/master/ledger").then(setLedger).catch(() => setLedger([]));
    api.get<any[]>("/api/master/payouts").then(setPayouts).catch(() => setPayouts([]));
    api.get<any>("/api/master/analytics").then(setAnalytics).catch(() => setAnalytics(null));
  }
  useEffect(load, []);

  async function toggle(p: PlanView) {
    setErr("");
    try {
      await api.post("/api/plans/" + p.id + "/publish", { status: p.status === "published" ? "draft" : "published" });
      load();
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function remove(p: PlanView) {
    if (!window.confirm("Supprimer definitivement cette fiche ?")) return;
    setErr("");
    try {
      await api.del("/api/plans/" + p.id);
      load();
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function askPayout(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      await api.post("/api/master/payouts", { amount: Number(amount) });
      setAmount("");
      setMsg("Demande de versement enregistree.");
      load();
    } catch (e: any) {
      setErr(e.message);
    }
  }

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Mon studio</h1>
          <p className="lede">Suivi des ventes, du solde et des versements. Chaque vente est partagee a 80 pour cent pour vous.</p>
        </div>
        <Link to="/studio/nouvelle" className="btn btn-primary">
          Nouvelle fiche
        </Link>
      </div>

      {err && <p className="alert">{err}</p>}
      {msg && <p className="ok">{msg}</p>}

      {stats && (
        <ul className="kpis">
          <li>
            <span className="kpi-label">Fiches publiees</span>
            <span className="kpi-value">{stats.published_plans}</span>
          </li>
          <li>
            <span className="kpi-label">Ventes</span>
            <span className="kpi-value">{stats.sales_count}</span>
          </li>
          <li>
            <span className="kpi-label">Revenu net cumule</span>
            <span className="kpi-value">{fmtDA(stats.earned_da)}</span>
          </li>
          <li>
            <span className="kpi-label">Solde disponible</span>
            <span className="kpi-value kpi-strong">{fmtDA(stats.available_da)}</span>
          </li>
          <li>
            <span className="kpi-label">En attente de versement</span>
            <span className="kpi-value">{fmtDA(stats.requested_da)}</span>
          </li>
          <li>
            <span className="kpi-label">Deja verse</span>
            <span className="kpi-value">{fmtDA(stats.paid_out_da)}</span>
          </li>
        </ul>
      )}

      <div className="tables">
        <section className="block">
          <h2>Mes fiches</h2>
          {mine.length === 0 ? (
            <p className="muted">Aucune fiche pour le moment.</p>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>Titre</th>
                  <th>Etat</th>
                  <th>Prix</th>
                  <th>Ventes</th>
                  <th>Note</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {mine.map((p) => (
                  <tr key={p.id}>
                    <td>
                      <Link to={"/fiche/" + p.id}>{p.title}</Link>
                    </td>
                    <td>
                      <span className={"state state-" + p.status}>
                        {p.status === "published" ? "publiee" : "brouillon"}
                      </span>
                    </td>
                    <td>{fmtDA(p.price)}</td>
                    <td>{p.sales_count}</td>
                    <td>{p.rating_count > 0 ? p.rating_avg.toFixed(1) : "-"}</td>
                    <td className="actions">
                      <Link className="btn btn-ghost btn-sm" to={"/studio/editer/" + p.id}>
                        Modifier
                      </Link>
                      <button className="btn btn-ghost btn-sm" onClick={() => toggle(p)}>
                        {p.status === "published" ? "Depublier" : "Publier"}
                      </button>
                      <button className="btn btn-ghost btn-sm" onClick={() => remove(p)}>
                        Supprimer
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </section>

        <section className="block">
          <h2>Ventes</h2>
          {sales.length === 0 ? (
            <p className="muted">Aucune vente pour le moment.</p>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>Fiche</th>
                  <th>Acheteur</th>
                  <th>Montant</th>
                  <th>Votre part</th>
                  <th>Date</th>
                </tr>
              </thead>
              <tbody>
                {sales.map((s: any) => (
                  <tr key={s.id}>
                    <td>{s.plan_title}</td>
                    <td>{s.buyer_name || "enseignant"}</td>
                    <td>{fmtDA(s.amount)}</td>
                    <td>{fmtDA(s.author_share)}</td>
                    <td>{fmtDate(s.paid_at || s.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </section>

        <section className="block">
          <h2>Journal des gains</h2>
          {ledger.length === 0 ? (
            <p className="muted">Aucun mouvement.</p>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>Date</th>
                  <th>Fiche</th>
                  <th>Brut</th>
                  <th>Commission</th>
                  <th>Net</th>
                </tr>
              </thead>
              <tbody>
                {ledger.map((l: any) => (
                  <tr key={l.id}>
                    <td>{fmtDate(l.created_at)}</td>
                    <td>{l.plan_title}</td>
                    <td>{fmtDA(l.gross_da)}</td>
                    <td>{fmtDA(l.commission_da)}</td>
                    <td>{fmtDA(l.net_da)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </section>

        <section className="block">
          <h2>Versements</h2>
          <form className="inline-form" onSubmit={askPayout}>
            <label className="grow">
              <span>Montant demande (minimum {stats ? fmtDA(stats.min_payout_da) : "1 500 DA"})</span>
              <input type="number" min={0} step={100} value={amount} onChange={(e) => setAmount(e.target.value)} />
            </label>
            <button className="btn btn-primary">Demander un versement</button>
          </form>
          {payouts.length === 0 ? (
            <p className="muted">Aucune demande pour le moment.</p>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th>Date</th>
                  <th>Montant</th>
                  <th>Etat</th>
                  <th>Paye le</th>
                </tr>
              </thead>
              <tbody>
                {payouts.map((p: any) => (
                  <tr key={p.id}>
                    <td>{fmtDate(p.created_at)}</td>
                    <td>{fmtDA(p.amount)}</td>
                    <td>
                      <span className={"state state-" + p.status}>{p.status === "paid" ? "paye" : "demande"}</span>
                    </td>
                    <td>{p.paid_at ? fmtDate(p.paid_at) : "-"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </section>

        {analytics && (
          <section className="block">
            <h2>Revenu par mois</h2>
            <table className="table">
              <thead>
                <tr>
                  <th>Mois</th>
                  <th>Ventes</th>
                  <th>Revenu net</th>
                </tr>
              </thead>
              <tbody>
                {(analytics.by_month || []).map((m: any) => (
                  <tr key={m.month}>
                    <td>{m.month}</td>
                    <td>{m.sales}</td>
                    <td>{fmtDA(m.revenue_da)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        )}
      </div>
    </section>
  );
}

interface Draft {
  title: string;
  subject: string;
  level: string;
  year: string;
  topic: string;
  objective: string;
  tags: string;
  price: number;
  free_preview: string;
  content: string;
  status: string;
}

const EMPTY: Draft = {
  title: "",
  subject: "comprehension_ecrite",
  level: "moyen",
  year: "",
  topic: "",
  objective: "",
  tags: "",
  price: 500,
  free_preview: "",
  content: "",
  status: "draft",
};

export function PlanEditor() {
  const { id } = useParams();
  const nav = useNavigate();
  const [d, setD] = useState<Draft>(EMPTY);
  const [materials, setMaterials] = useState<any[]>([]);
  const [quiz, setQuiz] = useState<any>(null);
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState(false);
  const editorRef = useRef<HTMLDivElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!id) return;
    api
      .get<PlanView>("/api/plans/" + id)
      .then((p) => {
        setD({
          title: p.title,
          subject: p.subject,
          level: p.level,
          year: p.year || "",
          topic: p.topic || "",
          objective: p.objective || "",
          tags: (p.tags || []).join(", "),
          price: p.price,
          free_preview: p.free_preview || "",
          content: p.content || "",
          status: p.status,
        });
        setMaterials(p.materials || []);
        setTimeout(() => {
          if (editorRef.current) editorRef.current.innerHTML = p.content || "";
        }, 30);
      })
      .catch((e) => setErr(e.message));
    api.get<any>("/api/quiz/" + id).then(setQuiz).catch(() => setQuiz(null));
  }, [id]);

  function fmt(cmd: string, val?: string) {
    document.execCommand(cmd, false, val);
    editorRef.current?.focus();
  }

  function link() {
    const url = window.prompt("Adresse du lien (https://...)");
    if (url) fmt("createLink", url);
  }

  function insertImage() {
    const url = window.prompt("Adresse de l'image (https://...)");
    if (url) fmt("insertImage", url);
  }

  async function upload(files: FileList | null) {
    if (!files || files.length === 0) return;
    setErr("");
    for (const f of Array.from(files)) {
      const fd = new FormData();
      fd.append("file", f);
      try {
        const r = await api.post<any>("/api/uploads", fd);
        setMaterials((m) => [...m, { file_id: r.id, name: r.name, size: r.size, ext: r.ext }]);
      } catch (e: any) {
        setErr(e.message);
      }
    }
    if (fileRef.current) fileRef.current.value = "";
  }

  function addQuestion() {
    const q = quiz || { title: "Quiz de verification", questions: [] };
    q.questions = [
      ...q.questions,
      { id: "q" + (q.questions.length + 1) + "_" + Date.now(), prompt: "", choices: ["", "", "", ""], answer: 0 },
    ];
    setQuiz({ ...q });
  }

  function setQ(i: number, patch: any) {
    const q = { ...quiz };
    q.questions = q.questions.slice();
    q.questions[i] = { ...q.questions[i], ...patch };
    setQuiz(q);
  }

  async function save(publish: boolean) {
    setErr("");
    setMsg("");
    setBusy(true);
    const content = editorRef.current ? editorRef.current.innerHTML : d.content;
    const body: any = {
      title: d.title,
      subject: d.subject,
      level: d.level,
      year: d.year,
      topic: d.topic,
      objective: d.objective,
      tags: d.tags.split(",").map((t) => t.trim()).filter(Boolean),
      price: Number(d.price),
      free_preview: d.free_preview,
      content,
      materials,
      status: publish ? "published" : d.status === "published" ? "published" : "draft",
    };
    if (quiz && quiz.questions.length > 0) {
      body.quiz = {
        title: quiz.title || "Quiz de verification",
        questions: quiz.questions.map((q: any) => ({
          id: q.id,
          prompt: q.prompt,
          choices: q.choices,
          answer: Number(q.answer),
        })),
      };
    }
    try {
      if (id) await api.put("/api/plans/" + id, body);
      else {
        const created = await api.post<PlanView>("/api/plans", body);
        if (!publish) nav("/studio/editer/" + created.id);
        else nav("/studio");
      }
      setMsg("Fiche enregistree.");
      if (id) setTimeout(() => nav("/studio"), 400);
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>{id ? "Modifier la fiche" : "Nouvelle fiche"}</h1>
          <p className="lede">Le contenu complet n'est visible qu'apres achat. L'apercu gratuit reste public.</p>
        </div>
        <Link to="/studio" className="btn btn-ghost">
          Retour au studio
        </Link>
      </div>

      {err && <p className="alert">{err}</p>}
      {msg && <p className="ok">{msg}</p>}

      <div className="editor-grid">
        <div>
          <label className="field">
            <span>Titre</span>
            <input value={d.title} onChange={(e) => setD({ ...d, title: e.target.value })} maxLength={120} />
          </label>
          <div className="row-3">
            <label className="field">
              <span>Matiere</span>
              <select value={d.subject} onChange={(e) => setD({ ...d, subject: e.target.value })}>
                <option value="comprehension_ecrite">Comprehension ecrite</option>
                <option value="comprehension_orale">Comprehension orale</option>
                <option value="production_orale">Production orale</option>
                <option value="production_ecrite">Production ecrite</option>
                <option value="grammaire">Grammaire</option>
                <option value="vocabulaire">Vocabulaire</option>
              </select>
            </label>
            <label className="field">
              <span>Niveau</span>
              <select value={d.level} onChange={(e) => setD({ ...d, level: e.target.value })}>
                <option value="primaire">Primaire</option>
                <option value="moyen">Moyen</option>
                <option value="secondaire">Secondaire</option>
              </select>
            </label>
            <label className="field">
              <span>Annee</span>
              <input value={d.year} onChange={(e) => setD({ ...d, year: e.target.value })} placeholder="1AM, 2AS..." />
            </label>
          </div>
          <label className="field">
            <span>Theme</span>
            <input value={d.topic} onChange={(e) => setD({ ...d, topic: e.target.value })} maxLength={120} />
          </label>
          <label className="field">
            <span>Objectif d'apprentissage</span>
            <input value={d.objective} onChange={(e) => setD({ ...d, objective: e.target.value })} maxLength={300} />
          </label>
          <div className="row-3">
            <label className="field">
              <span>Prix (DA)</span>
              <input
                type="number"
                min={0}
                step={50}
                value={d.price}
                onChange={(e) => setD({ ...d, price: Number(e.target.value) })}
              />
            </label>
            <label className="field grow-2">
              <span>Etiquettes, separees par des virgules</span>
              <input value={d.tags} onChange={(e) => setD({ ...d, tags: e.target.value })} />
            </label>
          </div>
          <label className="field">
            <span>Apercu gratuit</span>
            <textarea rows={4} value={d.free_preview} onChange={(e) => setD({ ...d, free_preview: e.target.value })} />
          </label>

          <div className="field">
            <span>Contenu de la sequence</span>
            <div className="toolbar" role="toolbar" aria-label="Mise en forme">
              <button type="button" onClick={() => fmt("bold")} aria-label="Gras">
                <strong>G</strong>
              </button>
              <button type="button" onClick={() => fmt("italic")} aria-label="Italique">
                <em>I</em>
              </button>
              <button type="button" onClick={() => fmt("formatBlock", "h3")}>
                Titre
              </button>
              <button type="button" onClick={() => fmt("formatBlock", "p")}>
                Paragraphe
              </button>
              <button type="button" onClick={() => fmt("insertUnorderedList")}>
                Liste
              </button>
              <button type="button" onClick={() => fmt("insertOrderedList")}>
                Liste numerotee
              </button>
              <button type="button" onClick={link}>
                Lien
              </button>
              <button type="button" onClick={insertImage}>
                Image
              </button>
            </div>
            <div
              className="rte prose"
              contentEditable
              suppressContentEditableWarning
              ref={editorRef}
              role="textbox"
              aria-multiline="true"
            />
          </div>
        </div>

        <aside>
          <div className="block">
            <h2>Supports joints</h2>
            <p className="muted">PDF, images, presentations, video. 15 Mo maximum par fichier.</p>
            <input ref={fileRef} type="file" multiple onChange={(e) => upload(e.target.files)} />
            {materials.length > 0 && (
              <ul className="materials">
                {materials.map((m) => (
                  <li key={m.file_id}>
                    <span className="mat-name">{m.name}</span>
                    <button
                      className="btn btn-ghost btn-sm"
                      onClick={() => setMaterials(materials.filter((x) => x.file_id !== m.file_id))}
                    >
                      Retirer
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <div className="block">
            <h2>Quiz</h2>
            {!quiz || quiz.questions.length === 0 ? (
              <p className="muted">Aucune question.</p>
            ) : (
              quiz.questions.map((q: any, i: number) => (
                <fieldset key={q.id} className="quiz-edit">
                  <legend>Question {i + 1}</legend>
                  <input
                    placeholder="Enonce"
                    value={q.prompt}
                    onChange={(e) => setQ(i, { prompt: e.target.value })}
                  />
                  {q.choices.map((c: string, ci: number) => (
                    <div key={ci} className="choice-row">
                      <input
                        type="radio"
                        name={"ans" + i}
                        checked={Number(q.answer) === ci}
                        onChange={() => setQ(i, { answer: ci })}
                        aria-label={"Bonne reponse " + (ci + 1)}
                      />
                      <input
                        placeholder={"Choix " + (ci + 1)}
                        value={c}
                        onChange={(e) => {
                          const cs = q.choices.slice();
                          cs[ci] = e.target.value;
                          setQ(i, { choices: cs });
                        }}
                      />
                    </div>
                  ))}
                  <button
                    className="btn btn-ghost btn-sm"
                    onClick={() => {
                      const qq = { ...quiz };
                      qq.questions = qq.questions.filter((_: any, k: number) => k !== i);
                      setQuiz(qq);
                    }}
                  >
                    Retirer la question
                  </button>
                </fieldset>
              ))
            )}
            <button className="btn btn-ghost btn-sm" onClick={addQuestion}>
              Ajouter une question
            </button>
          </div>

          <div className="block">
            <button className="btn btn-ghost btn-block" onClick={() => save(false)} disabled={busy}>
              Enregistrer le brouillon
            </button>
            <button className="btn btn-primary btn-block" onClick={() => save(true)} disabled={busy}>
              Publier la fiche
            </button>
          </div>
        </aside>
      </div>
    </section>
  );
}

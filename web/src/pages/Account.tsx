import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api, downloadFile, fmtDA, fmtDate, type CurrentUser, type LibraryEntry } from "../api";
import { useAuth } from "../auth";

export function LoginPage() {
  const { login, verifyOtp } = useAuth();
  const nav = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [challenge, setChallenge] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      const r = await login(email, password);
      if (r.requires_2fa && r.challenge) setChallenge(r.challenge);
      else nav("/");
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  }

  async function submitCode(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      await verifyOtp(challenge, code);
      nav("/");
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="auth-wrap">
      <div className="auth-card">
        <h1>Connexion</h1>
        <p className="lede">Accedez a vos fiches achetees ou a votre studio.</p>
        {err && <p className="alert">{err}</p>}
        {!challenge ? (
          <form onSubmit={submit}>
            <label className="field">
              <span>Adresse email</span>
              <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" />
            </label>
            <label className="field">
              <span>Mot de passe</span>
              <input
                type="password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete="current-password"
              />
            </label>
            <button className="btn btn-primary btn-block" disabled={busy}>
              {busy ? "Connexion..." : "Se connecter"}
            </button>
          </form>
        ) : (
          <form onSubmit={submitCode}>
            <p className="muted">Saisissez le code a 6 chiffres de votre application d'authentification.</p>
            <label className="field">
              <span>Code de verification</span>
              <input value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" maxLength={6} required />
            </label>
            <button className="btn btn-primary btn-block" disabled={busy}>
              Valider
            </button>
          </form>
        )}
        <p className="fine">
          Pas encore de compte ? <Link to="/inscription">Creer un compte</Link>
        </p>
      </div>
    </section>
  );
}

export function SignupPage() {
  const { signup } = useAuth();
  const nav = useNavigate();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState("teacher");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      await signup(name, email, password, role);
      nav("/");
    } catch (e: any) {
      setErr(e.message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="auth-wrap">
      <div className="auth-card">
        <h1>Creer un compte</h1>
        <p className="lede">Un compte enseignant pour acheter, un compte maitre pour publier.</p>
        {err && <p className="alert">{err}</p>}
        <form onSubmit={submit}>
          <label className="field">
            <span>Nom complet</span>
            <input required value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />
          </label>
          <label className="field">
            <span>Adresse email</span>
            <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" />
          </label>
          <label className="field">
            <span>Mot de passe</span>
            <input
              type="password"
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="new-password"
            />
          </label>
          <fieldset className="field">
            <legend>Je m'inscris comme</legend>
            <label className="quiz-choice">
              <input type="radio" checked={role === "teacher"} onChange={() => setRole("teacher")} />
              <span>Enseignant, j'achete des fiches</span>
            </label>
            <label className="quiz-choice">
              <input type="radio" checked={role === "master_teacher"} onChange={() => setRole("master_teacher")} />
              <span>Maitre, je publie et je vends</span>
            </label>
          </fieldset>
          <button className="btn btn-primary btn-block" disabled={busy}>
            {busy ? "Creation..." : "Creer mon compte"}
          </button>
        </form>
        <p className="fine">
          Deja inscrit ? <Link to="/connexion">Se connecter</Link>
        </p>
      </div>
    </section>
  );
}

export function TeacherSpace() {
  const { user } = useAuth();
  const [lib, setLib] = useState<LibraryEntry[]>([]);
  const [orders, setOrders] = useState<any[]>([]);
  const [err, setErr] = useState("");

  useEffect(() => {
    api.get<LibraryEntry[]>("/api/orders/library").then(setLib).catch((e) => setErr(e.message));
    api.get<any[]>("/api/orders/my").then(setOrders).catch(() => setOrders([]));
  }, []);

  const spend = orders.filter((o) => o.order.status === "paid").reduce((s, o) => s + o.order.amount, 0);

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Mon espace</h1>
          <p className="lede">Vos fiches achetees, vos commandes et leurs codes de confirmation.</p>
        </div>
      </div>
      {err && <p className="alert">{err}</p>}

      <ul className="kpis">
        <li>
          <span className="kpi-label">Fiches achetees</span>
          <span className="kpi-value">{lib.length}</span>
        </li>
        <li>
          <span className="kpi-label">Depenses cumulees</span>
          <span className="kpi-value">{fmtDA(spend)}</span>
        </li>
        <li>
          <span className="kpi-label">Commandes en attente</span>
          <span className="kpi-value">{orders.filter((o) => o.order.status !== "paid").length}</span>
        </li>
      </ul>

      <section className="block">
        <h2>Ma bibliotheque</h2>
        {lib.length === 0 ? (
          <div className="empty">
            <p>Aucune fiche achetee pour le moment.</p>
            <Link to="/" className="btn btn-primary">
              Parcourir le catalogue
            </Link>
          </div>
        ) : (
          <ul className="cards">
            {lib.map((it) => (
              <li key={it.order_id} className="card">
                <div className="card-link">
                  <h3>
                    <Link to={"/fiche/" + it.plan.id}>{it.plan.title}</Link>
                  </h3>
                  <p className="card-meta">
                    Achetee le {fmtDate(it.purchased_at)}, {fmtDA(it.plan.price)}
                  </p>
                  <ul className="materials">
                    {it.materials.map((m) => (
                      <li key={m.file_id}>
                        <span className="mat-name">{m.name}</span>
                        <button
                          className="btn btn-ghost btn-sm"
                          onClick={() => downloadFile(m.file_id, m.name).catch((e) => setErr(e.message))}
                        >
                          Telecharger
                        </button>
                      </li>
                    ))}
                  </ul>
                  {it.plan.has_quiz && <p className="fine">Quiz disponible sur la fiche.</p>}
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="block">
        <h2>Mes commandes</h2>
        {orders.length === 0 ? (
          <p className="muted">Aucune commande.</p>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Fiche</th>
                <th>Montant</th>
                <th>Moyen</th>
                <th>Etat</th>
                <th>Code</th>
                <th>Date</th>
              </tr>
            </thead>
            <tbody>
              {orders.map((o: any) => (
                <tr key={o.order.id}>
                  <td>{o.order.plan_title}</td>
                  <td>{fmtDA(o.order.amount)}</td>
                  <td>{o.order.method === "chargily" ? "Chargily" : "Virement"}</td>
                  <td>
                    <span className={"state state-" + o.order.status}>{labelState(o.order.status)}</span>
                  </td>
                  <td>{o.order.confirm_code || "-"}</td>
                  <td>{fmtDate(o.order.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
      {user && user.role === "master_teacher" && (
        <p className="fine">
          Vous etes inscrit comme maitre: <Link to="/studio">ouvrir mon studio</Link>.
        </p>
      )}
    </section>
  );
}

function labelState(s: string) {
  const m: Record<string, string> = {
    paid: "payee et livree",
    pending_transfer: "virement en attente",
    pending_payment: "paiement en attente",
    cancelled: "annulee",
  };
  return m[s] || s;
}

export function ProfilePage() {
  const { user, refresh, logout } = useAuth();
  const [name, setName] = useState(user?.name || "");
  const [phone, setPhone] = useState(user?.phone || "");
  const [wilaya, setWilaya] = useState(user?.wilaya || "");
  const [bio, setBio] = useState(user?.bio || "");
  const [payoutInfo, setPayoutInfo] = useState(user?.payout_info || "");
  const [activity, setActivity] = useState<any[]>([]);
  const [secret, setSecret] = useState<any>(null);
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");

  useEffect(() => {
    api.get<any[]>("/api/me/activity").then(setActivity).catch(() => setActivity([]));
  }, []);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setMsg("");
    try {
      await api.put<CurrentUser>("/api/me", { name, phone, wilaya, bio, payout_info: payoutInfo });
      await refresh();
      setMsg("Profil mis a jour.");
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function startTotp() {
    setErr("");
    try {
      setSecret(await api.post<any>("/api/auth/2fa/setup", {}));
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function confirmTotp(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      await api.post("/api/auth/2fa/confirm", { code });
      setSecret(null);
      setCode("");
      await refresh();
      setMsg("Double authentification activee.");
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function resetTotp(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      await api.post("/api/auth/2fa/reset", { password, code });
      setPassword("");
      setCode("");
      await refresh();
      setMsg("Double authentification desactivee.");
    } catch (e: any) {
      setErr(e.message);
    }
  }

  if (!user) return <p className="muted">Chargement...</p>;

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Mon profil</h1>
          <p className="lede">
            {user.email}, compte {user.role === "master_teacher" ? "maitre" : user.role === "admin" ? "administration" : "enseignant"}.
          </p>
        </div>
        <button className="btn btn-ghost" onClick={logout}>
          Se deconnecter
        </button>
      </div>

      {err && <p className="alert">{err}</p>}
      {msg && <p className="ok">{msg}</p>}

      <div className="editor-grid">
        <form className="block" onSubmit={save}>
          <h2>Informations</h2>
          <label className="field">
            <span>Nom complet</span>
            <input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />
          </label>
          <label className="field">
            <span>Telephone</span>
            <input value={phone} onChange={(e) => setPhone(e.target.value)} maxLength={20} />
          </label>
          <label className="field">
            <span>Wilaya</span>
            <input value={wilaya} onChange={(e) => setWilaya(e.target.value)} placeholder="Alger, Oran, Setif..." />
          </label>
          <label className="field">
            <span>Biographie</span>
            <textarea rows={4} value={bio} onChange={(e) => setBio(e.target.value)} maxLength={800} />
          </label>
          <label className="field">
            <span>Coordonnees de versement (RIB, CCP)</span>
            <input value={payoutInfo} onChange={(e) => setPayoutInfo(e.target.value)} maxLength={300} />
          </label>
          <button className="btn btn-primary">Enregistrer</button>
        </form>

        <div>
          <div className="block">
            <h2>Double authentification</h2>
            {user.totp_enabled ? (
              <>
                <p className="ok">Active sur ce compte.</p>
                <form className="inline-form" onSubmit={resetTotp}>
                  <label className="grow">
                    <span>Mot de passe pour desactiver</span>
                    <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required />
                  </label>
                  <label className="grow">
                    <span>Code a 6 chiffres</span>
                    <input value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" maxLength={6} required />
                  </label>
                  <button className="btn btn-ghost">Desactiver</button>
                </form>
              </>
            ) : !secret ? (
              <>
                <p className="muted">Ajoutez une seconde verification a la connexion.</p>
                <button className="btn btn-ghost" onClick={startTotp}>
                  Activer la double authentification
                </button>
              </>
            ) : (
              <form onSubmit={confirmTotp}>
                <p className="muted">{secret.hint}</p>
                <p className="secret">
                  Cle: <code>{secret.secret}</code>
                </p>
                <p className="fine">Lien otpauth: {secret.otpauth}</p>
                <label className="field">
                  <span>Code a 6 chiffres</span>
                  <input value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" maxLength={6} required />
                </label>
                <button className="btn btn-primary">Confirmer</button>
              </form>
            )}
          </div>

          <div className="block">
            <h2>Historique d'activite</h2>
            {activity.length === 0 ? (
              <p className="muted">Aucune activite enregistree.</p>
            ) : (
              <ul className="activity">
                {activity.map((a, i) => (
                  <li key={i}>
                    <span className="chip chip-quiet">{a.kind}</span>
                    <span>{a.message}</span>
                    <span className="muted">{fmtDate(a.at)}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}

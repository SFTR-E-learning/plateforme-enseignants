import { useEffect, useState } from "react";
import { api, fmtDA, fmtDate } from "../api";

export function AdminPage() {
  const [transfers, setTransfers] = useState<any[]>([]);
  const [payouts, setPayouts] = useState<any[]>([]);
  const [codes, setCodes] = useState<Record<string, string>>({});
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");

  function load() {
    api
      .get<{ transfers: any[]; payouts: any[] }>("/api/admin/pending")
      .then((r) => {
        setTransfers(r.transfers || []);
        setPayouts(r.payouts || []);
      })
      .catch((e) => setErr(e.message));
  }
  useEffect(load, []);

  async function confirmTransfer(id: string) {
    setErr("");
    setMsg("");
    try {
      await api.post("/api/admin/transfers/" + id + "/confirm", { code: codes[id] || "" });
      setMsg("Virement confirme, la fiche est livree.");
      load();
    } catch (e: any) {
      setErr(e.message);
    }
  }

  async function markPaid(id: string) {
    setErr("");
    setMsg("");
    try {
      await api.post("/api/admin/payouts/" + id + "/paid", {});
      setMsg("Versement marque comme paye.");
      load();
    } catch (e: any) {
      setErr(e.message);
    }
  }

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Administration</h1>
          <p className="lede">Confirmation des virements recus et suivi des demandes de versement.</p>
        </div>
        <button className="btn btn-ghost" onClick={load}>
          Rafraichir
        </button>
      </div>

      {err && <p className="alert">{err}</p>}
      {msg && <p className="ok">{msg}</p>}

      <section className="block">
        <h2>Virements en attente</h2>
        {transfers.length === 0 ? (
          <p className="muted">Aucun virement en attente.</p>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Commande</th>
                <th>Fiche</th>
                <th>Montant</th>
                <th>Date</th>
                <th>Code recu</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {transfers.map((o) => (
                <tr key={o.id}>
                  <td>{o.id.slice(0, 8)}</td>
                  <td>{o.plan_title}</td>
                  <td>{fmtDA(o.amount)}</td>
                  <td>{fmtDate(o.created_at)}</td>
                  <td>
                    <input
                      aria-label={"Code de confirmation " + o.id.slice(0, 8)}
                      value={codes[o.id] || ""}
                      onChange={(e) => setCodes({ ...codes, [o.id]: e.target.value })}
                      maxLength={6}
                    />
                  </td>
                  <td>
                    <button className="btn btn-primary btn-sm" onClick={() => confirmTransfer(o.id)}>
                      Confirmer
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>

      <section className="block">
        <h2>Demandes de versement</h2>
        {payouts.length === 0 ? (
          <p className="muted">Aucune demande en attente.</p>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th>Demande</th>
                <th>Montant</th>
                <th>Date</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {payouts.map((p) => (
                <tr key={p.id}>
                  <td>{p.id.slice(0, 8)}</td>
                  <td>{fmtDA(p.amount)}</td>
                  <td>{fmtDate(p.created_at)}</td>
                  <td>
                    <button className="btn btn-primary btn-sm" onClick={() => markPaid(p.id)}>
                      Marquer comme paye
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
    </section>
  );
}

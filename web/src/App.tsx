import type { ReactNode } from "react";
import { NavLink, Navigate, Route, Routes, useLocation } from "react-router-dom";
import { useAuth } from "./auth";
import { Marketplace, PlanDetailPage } from "./pages/Public";
import { Studio, PlanEditor } from "./pages/Studio";
import { TeacherSpace, ProfilePage, LoginPage, SignupPage } from "./pages/Account";
import { AdminPage } from "./pages/Admin";

function Shell({ children }: { children: ReactNode }) {
  const { user, logout } = useAuth();
  const loc = useLocation();
  const onAuth = loc.pathname === "/connexion" || loc.pathname === "/inscription";

  return (
    <div className="app">
      <header className="topbar">
        <NavLink to="/" className="brand" aria-label="Accueil PlateformeDZ">
          <img src="/logo-horizontal-fond-sombre.svg" alt="PlateformeDZ" height={26} />
        </NavLink>
        <nav className="nav">
          <NavLink to="/" end>
            Catalogue
          </NavLink>
          {user && user.role === "master_teacher" && <NavLink to="/studio">Mon studio</NavLink>}
          {user && <NavLink to="/espace">Mon espace</NavLink>}
          {user && <NavLink to="/profil">Profil</NavLink>}
        </nav>
        <div className="topbar-right">
          {user ? (
            <>
              <span className="who">
                {user.name} <span className="role-tag">{user.role === "master_teacher" ? "maitre" : "enseignant"}</span>
              </span>
              <button className="btn btn-ghost btn-sm" onClick={logout}>
                Deconnexion
              </button>
            </>
          ) : (
            !onAuth && (
              <>
                <NavLink to="/connexion" className="btn btn-ghost btn-sm">
                  Connexion
                </NavLink>
                <NavLink to="/inscription" className="btn btn-primary btn-sm">
                  Creer un compte
                </NavLink>
              </>
            )
          )}
        </div>
      </header>
      <main className="page">{children}</main>
      <footer className="foot">
        <span>PlateformeDZ, fiches et sequences d'anglais pour les enseignants algeriens.</span>
        <span>Paiement Chargily en mode test, virement bancaire avec code de confirmation.</span>
      </footer>
    </div>
  );
}

function Private({ children, role }: { children: ReactNode; role?: string }) {
  const { user, ready } = useAuth();
  if (!ready) return <p className="muted">Chargement...</p>;
  if (!user) return <Navigate to="/connexion" replace />;
  if (role && user.role !== role && user.role !== "admin") return <Navigate to="/" replace />;
  return <>{children}</>;
}

export default function App() {
  const { ready } = useAuth();
  if (!ready) return <p className="muted" style={{ padding: 40 }}>Chargement...</p>;
  return (
    <Shell>
      <Routes>
        <Route path="/" element={<Marketplace />} />
        <Route path="/fiche/:id" element={<PlanDetailPage />} />
        <Route path="/connexion" element={<LoginPage />} />
        <Route path="/inscription" element={<SignupPage />} />
        <Route
          path="/espace"
          element={
            <Private>
              <TeacherSpace />
            </Private>
          }
        />
        <Route
          path="/studio"
          element={
            <Private role="master_teacher">
              <Studio />
            </Private>
          }
        />
        <Route
          path="/studio/nouvelle"
          element={
            <Private role="master_teacher">
              <PlanEditor />
            </Private>
          }
        />
        <Route
          path="/studio/editer/:id"
          element={
            <Private role="master_teacher">
              <PlanEditor />
            </Private>
          }
        />
        <Route
          path="/profil"
          element={
            <Private>
              <ProfilePage />
            </Private>
          }
        />
        <Route
          path="/admin"
          element={
            <Private role="admin">
              <AdminPage />
            </Private>
          }
        />
        <Route path="*" element={<p className="muted">Page introuvable.</p>} />
      </Routes>
    </Shell>
  );
}
